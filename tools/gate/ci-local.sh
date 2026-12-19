#!/usr/bin/env bash
# Runs every job of .github/workflows/ci.yml on this machine, Lighthouse alone and last so scores are not skewed; never pushes.
# Usage: ci-local.sh [--only a,b] [--skip a,b] [--fast] [--budget PCT]
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

all_jobs=(check cross postgres web layout-integrity lighthouse-portal lighthouse-site)
only=""
run_one=""
skip=""
fast=0
budget=80
while [ $# -gt 0 ]; do
  case "$1" in
    --only) only=$2; shift 2 ;;
    --skip) skip=$2; shift 2 ;;
    --fast) fast=1; shift ;;
    --budget) budget=$2; shift 2 ;;
    --run-job) run_one=$2; shift 2 ;;
    -h|--help) sed -n 2,3p "$0"; exit 0 ;;
    *) echo "unknown flag: $1" >&2; exit 2 ;;
  esac
done
[ "$budget" -le 90 ] || { echo "budget above 90 refused" >&2; exit 2; }

has() { case ",$2," in *",$1,"*) return 0 ;; esac; return 1; }
jobs_to_run=()
for j in "${all_jobs[@]}"; do
  if [ -n "$only" ]; then has "$j" "$only" || continue; fi
  has "$j" "$skip" && continue
  if [ "$fast" = 1 ]; then
    case "$j" in cross|lighthouse-portal|lighthouse-site) continue ;; esac
  fi
  jobs_to_run+=("$j")
done
[ ${#jobs_to_run[@]} -gt 0 ] || { echo "no job selected" >&2; exit 2; }

cores=$(nproc)
use=$(( cores * budget / 100 ))
[ "$use" -ge 1 ] || use=1
cpus="0-$((use - 1))"
lanes=$(( use / 3 ))
[ "$lanes" -ge 2 ] || lanes=2
export GOMAXPROCS=$use
export CI=1
chromium=${PW_CHROMIUM:-$(command -v chromium || command -v chromium-browser || command -v google-chrome || true)}

logdir="$root/.ci-local"
[ -n "$run_one" ] || rm -rf "$logdir"
mkdir -p "$logdir"
export root logdir chromium

free_port() { python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])'; }

web_install() {
  [ -d "$root/web/node_modules" ] && return 0
  (cd "$root/web" && corepack enable >/dev/null 2>&1 || true; pnpm install --frozen-lockfile --node-linker=hoisted --ignore-scripts)
}

web_build() {
  (
    flock 9
    if [ ! -f "$logdir/web-built" ]; then
      web_install
      (cd "$root/web" && pnpm build)
      touch "$logdir/web-built"
    fi
  ) 9>"$logdir/web-build.lock"
}

job_check() {
  test -z "$(gofmt -l .)" || { gofmt -l .; return 1; }
  go vet ./...
  go build ./...
  go test -race -count=1 ./...
}

job_cross() {
  local os arch
  for os in linux darwin windows; do
    for arch in amd64 arm64; do
      echo "build $os/$arch"
      GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -o /dev/null ./cmd/mitoshi
    done
  done
}

job_postgres() {
  local port
  port=$(free_port)
  name="mitoshi-ci-local-$$-$port"
  trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
  docker run --detach --name "$name" --publish "127.0.0.1:$port:5432" \
    --env POSTGRES_PASSWORD=postgres --env POSTGRES_DB=mitoshi_test \
    postgres:17@sha256:2c8b5bd9fc09bfde001dd6a6f7cd19294a20be098d555b64c945a1de8a233a49 >/dev/null
  local i
  for i in $(seq 1 60); do
    docker exec "$name" pg_isready -U postgres -d mitoshi_test >/dev/null 2>&1 && break
    sleep 1
  done
  docker exec "$name" pg_isready -U postgres -d mitoshi_test
  MITOSHI_TEST_POSTGRES_DSN="postgres://postgres:postgres@127.0.0.1:$port/mitoshi_test?sslmode=disable" \
    go test -race -count=1 ./internal/store/...
}

job_web() {
  web_install
  cd "$root/web"
  pnpm typecheck
  pnpm lint
  pnpm test
  web_build
}

job_layout_integrity() {
  web_build
  go build -o "$root/mitoshi" ./cmd/mitoshi
  local port
  port=$(free_port)
  cd "$root/web"
  if ! grep -q PW_PORT playwright.config.ts; then
    port=7788
    if ss -ltn | grep -q "127.0.0.1:$port "; then
      echo "playwright.config.ts has no PW_PORT support and 127.0.0.1:$port is busy; stop what listens there or use a config that reads PW_PORT"
      return 1
    fi
  fi
  if [ -z "$chromium" ]; then pnpm exec playwright install chromium; fi
  PW_PORT=$port PW_CHROMIUM=$chromium \
    pnpm exec playwright test --trace retain-on-failure
}

lhci_run() {
  local dir=$1 preset=$2 cfg=$3 args attempt
  args=(--config="$cfg" "--upload.outputDir=.lighthouseci/$preset")
  [ "$preset" = desktop ] && args+=(--collect.settings.preset=desktop)
  cd "$dir"
  for attempt in 1 2 3; do
    if CHROME_PATH=$chromium npx --yes @lhci/cli@0.15.1 autorun "${args[@]}" 2>&1 | tee "$logdir/lhci.out"; then return 0; fi
    grep -q NO_NAVSTART "$logdir/lhci.out" || return 1
    echo "Chrome did not record the trace (NO_NAVSTART), attempt $attempt of 3"
  done
  return 1
}

job_lighthouse_portal() {
  web_build
  go build -o "$logdir/mitoshi-portal" ./cmd/mitoshi
  local port rc=0
  port=$(free_port)
  home=$(mktemp -d)
  sed "s/127.0.0.1:7788/127.0.0.1:$port/g" "$root/web/lighthouserc.json" >"$logdir/lighthouserc-portal.json"
  HOME=$home "$logdir/mitoshi-portal" serve --open=false --addr "127.0.0.1:$port" >"$logdir/portal-server.log" 2>&1 &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true; rm -rf "$home"' EXIT
  local i ready=0
  for i in $(seq 1 60); do
    curl --fail --silent --output /dev/null "http://127.0.0.1:$port/readyz" && { ready=1; break; }
    sleep 1
  done
  [ "$ready" = 1 ] || { cat "$logdir/portal-server.log"; echo "/readyz never answered 200"; return 1; }
  lhci_run "$root/web" mobile "$logdir/lighthouserc-portal.json" || rc=1
  lhci_run "$root/web" desktop "$logdir/lighthouserc-portal.json" || rc=1
  return $rc
}

job_lighthouse_site() {
  local port rc=0
  port=$(free_port)
  cd "$root/docs/site"
  bun install --frozen-lockfile
  bun run build
  sed "s/4173/$port/g" lighthouserc.json >"$logdir/lighthouserc-site.json"
  lhci_run "$root/docs/site" mobile "$logdir/lighthouserc-site.json" || rc=1
  lhci_run "$root/docs/site" desktop "$logdir/lighthouserc-site.json" || rc=1
  return $rc
}

start_job() {
  local j=$1 rc=0 t0 t1
  t0=$(date +%s.%N)
  nice -n 19 taskset -c "$cpus" "$0" --run-job "$j" --budget "$budget" >"$logdir/$j.log" 2>&1 || rc=$?
  t1=$(date +%s.%N)
  printf '%s %s %.1fs %s\n' "$j" "$([ "$rc" = 0 ] && echo ok || echo FAIL)" "$(echo "$t1 - $t0" | bc)" ".ci-local/$j.log" >"$logdir/$j.result"
}

if [ -n "$run_one" ]; then
  fn="job_${run_one//-/_}"
  cd "$root"
  "$fn"
  exit 0
fi

for j in "${jobs_to_run[@]}"; do
  case "$j" in lighthouse-*) continue ;; esac
  while [ "$(jobs -rp | wc -l)" -ge "$lanes" ]; do wait -n || true; done
  start_job "$j" &
done
wait
for j in "${jobs_to_run[@]}"; do
  case "$j" in lighthouse-*) start_job "$j" ;; esac
done

fail=0
for j in "${jobs_to_run[@]}"; do
  line=$(cat "$logdir/$j.result")
  printf '%-20s %-5s %8s  %s\n' $line
  case "$line" in *" FAIL "*) fail=1 ;; esac
done
exit $fail
