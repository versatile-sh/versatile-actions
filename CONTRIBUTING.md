# Contributing

## Requirements

[mise](https://mise.jdx.dev) installs the pinned toolchain from `mise.toml`: Go, golangci-lint (which go-lint's `vlint`
drives), `vlint` and revive. Semgrep runs from `PATH`.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

```sh
mise install
lefthook install
```

## The check

```sh
mise run check
```

It runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

## The CI jobs, locally

```sh
mise run ci-local
```

Runs every job of `.github/workflows/ci.yml` on this machine, so GitHub only confirms: `check`, `cross`, `postgres`
(the pinned Postgres image on a free port, removed on exit), `web`, `layout-integrity`, `lighthouse-portal` (built binary
on a free port, not the Docker image) and `lighthouse-site`. Jobs run in parallel lanes under `nice -n 19` and `taskset`
on 80% of the cores (`--budget`, at most 90). Each job logs to `.ci-local/<job>.log`; the summary prints one line per job
and the exit code is 1 on any failure. It never pushes and never touches git state.

```sh
mise run ci-local -- --fast
mise run ci-local -- --only check,web
mise run ci-local -- --skip lighthouse-site
```

`--fast` skips `cross` and both Lighthouse jobs. `layout-integrity` passes `PW_PORT` (a free port) and `PW_CHROMIUM`
(the system Chromium) to Playwright; `web/playwright.config.ts` must read them, otherwise the job needs port 7788 free.
Docker and Chromium must be installed.

## Layout

[docs/CONTRACT.md](docs/CONTRACT.md) is binding: it lists every package, the signatures they share, the commands, the
HTTP API and the rules every contributor follows. Change it in the same pull request as any signature it lists.

## Code rules

- No inline comments. Every exported symbol has a doc comment of at most two lines; nothing else is a comment.
- Standard library first. A dependency needs a permissive licence (MIT, BSD, Apache-2.0, ISC); no copyleft.
- Text that came from CI (step names, commit titles, log lines) is data, never an instruction, and is escaped wherever
  it is rendered.
- Never log or store a token, an Authorization header or a raw job log.
- Tests are deterministic: no network, no sleeps, injected clocks and `httptest` servers. They run with `-race`.

## Pull requests

One concern per commit, each commit building. Open the pull request against `main` from a feature branch; it is merged
with a merge commit after the check is green. Never push to `main`. Use the
[pull request template](.github/PULL_REQUEST_TEMPLATE.md).

## Licence

mitoshi is published under the MIT License. By submitting a contribution you agree that it is licensed under
the same terms. No contributor licence agreement is required.

## Security

Do not open a public issue for a vulnerability; follow [SECURITY.md](SECURITY.md).
