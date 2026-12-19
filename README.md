<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-dark.svg">
    <img src="docs/assets/banner-hero-light.svg" alt="Mitoshi: see every GitHub Actions run, before it ends. A live x-ray with every job and step with its share of the run, resource use per step, shard balance, trends against history, and findings an AI agent can act on." width="100%">
  </picture>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-informational" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/go-1.27-informational" alt="Go 1.27">
  <img src="https://img.shields.io/badge/release-none%20yet-lightgrey" alt="Release: none yet">
  <a href="https://github.com/versatile-sh"><img src="https://img.shields.io/badge/github-versatile--sh-informational" alt="GitHub: versatile-sh"></a>
  <a href="https://github.com/versatile-sh/mitoshi/stargazers"><img src="https://img.shields.io/github/stars/versatile-sh/mitoshi?style=flat&label=stars" alt="GitHub stars"></a>
</p>

<p align="center">
  <b><a href="#install">Install</a></b> &nbsp;·&nbsp;
  <b><a href="#quick-start">Quick start</a></b> &nbsp;·&nbsp;
  <b><a href="#results">What you see</a></b> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="#hotplug">Hotplug</a> &nbsp;·&nbsp;
  <a href="#deploy">Deploy</a> &nbsp;·&nbsp;
  <a href="#ai-setup">AI setup</a> &nbsp;·&nbsp;
  <a href="docs/README.md">Docs</a>
</p>

Mitoshi (見通し, Japanese for visibility and foresight) lets you see every GitHub Actions run, before it ends. It is a live x-ray of runs for developers and the agents that work with them: every run, job and step with its share of the job, the CPU, memory and disk each step used, where the runner saturated, how well shards are balanced, whether a step got better or worse against its history, and findings an AI agent can act on.

**Status: there is no published release yet.** Every path below works from source today; the installer and the action switch to release archives, with checksums and provenance, the day a tag exists.

<a id="install"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-install-dark.svg">
  <img src="docs/assets/section-install-light.svg" alt="Install" width="100%">
</picture>

Mitoshi is one static binary, `mitoshi`. Linux and macOS, amd64 and arm64, for the installer; Windows builds from source.

1. One line. With no release it builds the `main` branch with `go install` (needs Go 1.27.3 or later) and says so; with a release it downloads the archive for your platform, checks it against the release `checksums.txt`, runs `gh attestation verify` when `gh` is signed in, and installs into `~/.local/bin` (no sudo):

   ```sh
   curl -fsSL mitoshi.versatile.sh/install | sh
   ```

   Pick the directory or the version with `curl -fsSL mitoshi.versatile.sh/install | sh -s -- -b /usr/local/bin v0.1.0`.
2. Release archive, by hand, once a release exists: download `mitoshi_<version>_<os>_<arch>.tar.gz` and `checksums.txt` from [Releases](https://github.com/versatile-sh/mitoshi/releases), check the hash, and verify the provenance as in [docs/VERIFY.md](docs/VERIFY.md).
3. `go install` compiles `main` from source. The dashboard (`web/static`) is generated and not committed, so a `go install` or a plain `go build` binary has no web UI; the terminal views, `analyze`, `run` and the MCP server work. Use a release, the container image, or build the dashboard first (`cd web && pnpm install --frozen-lockfile && pnpm build`):

   ```sh
   go install github.com/versatile-sh/mitoshi/cmd/mitoshi@main
   ```
4. From a clone:

   ```sh
   git clone https://github.com/versatile-sh/mitoshi
   cd mitoshi
   (cd web && pnpm install --frozen-lockfile && pnpm build)
   go build ./cmd/mitoshi
   ```
5. Container, from a clone, until an image is published (it builds the dashboard): `docker build -f deploy/Dockerfile --target source -t mitoshi:local .`
6. Let an agent do it: [AI setup](#ai-setup).

<a id="quick-start"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-quick-start-dark.svg">
  <img src="docs/assets/section-quick-start-light.svg" alt="Quick start" width="100%">
</picture>

```sh
mitoshi serve --repo owner/name --open
mitoshi watch <run-url>
mitoshi analyze <run-url> --format md
claude mcp add mitoshi -- mitoshi mcp
```

| Command | Does |
|---|---|
| `serve` | Local dashboard of every run of the repositories you name and the ones your GitHub token can see, live, on `127.0.0.1:7788` |
| `watch` | The same, opened on one run URL |
| `analyze` | One run to JSON or Markdown; `--fail-on high` exits 3 on a finding at or above that severity |
| `mcp` | A read-only MCP server on stdio for agents |
| `server` | The shared team server ([Deploy](#deploy)) |

The token comes from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`, in that order, and stays in the process. Nothing is needed in your workflows.

<a id="results"></a>

## What you see

A run page says a step took 14 minutes. Mitoshi adds what it does not: the percent of each job a step took, a progress estimate for the step under way, CPU, memory and disk per step, the sibling jobs of a matrix that finish far apart, and the trend of every step against earlier comparable runs.

From a real public run of 28 jobs kept as the test fixture `internal/model/testdata/vtc-675-attempt1.run.json`, the shard balance Mitoshi computes:

| Job group | Jobs | Slowest vs mean | Reading |
|---|---|---|---|
| `portability (windows-latest)` | 4 | 2.70 (822 s vs about 305 s) | one shard carries the others |
| `portability (macos-15-intel)` | 3 | 2.16 (1829 s, timeout 30 min) | one shard near its timeout |
| `test-shard` | 4 | 1.14 | balanced |
| `race` | 6 | 1.20 | balanced |

Every finding is deterministic, with its evidence, its baseline and a suggested fix, as JSON, Markdown, a step summary, a pull request comment or over MCP.

| Output | How |
|---|---|
| JSON | `analyze <run-url>` |
| Markdown | `analyze <run-url> --format md` |
| Step summary | `analyze <run-url> --summary` appends it to `$GITHUB_STEP_SUMMARY` |
| Pull request comment | `analyze <run-url> --comment` keeps one comment up to date; needs `pull-requests: write` |
| Exit status | `--fail-on <severity>` |
| MCP | `list_runs`, `get_run`, `analyze_run`, `get_fix_prompt`, `get_findings`, `compare_runs`; on the server endpoint also `get_diagnosis`, `get_insights`, `get_trend`, `search_logs`, `get_pr`, `get_flaky_tests`, `get_test_profile`, `get_webhook_health`, `get_queue`, `get_cost` |

<a id="how-it-works"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-how-it-works-dark.svg">
  <img src="docs/assets/section-how-it-works-light.svg" alt="How it works" width="100%">
</picture>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-architecture-dark.svg">
    <img src="docs/assets/diagram-architecture-light.svg" alt="How the parts connect. A GitHub source feeds a live poller. The poller feeds the engine, which runs the detectors and builds one view per run. The serve, watch, server, analyze and mcp commands all read that view. A sampler inside the job sends readings through a relay to the ingest of the poller or the server." width="100%">
  </picture>
</p>

1. A source reads runs, jobs and steps from the GitHub API, with ETag caching and rate-limit handling.
2. Optionally, a sampler inside the job records CPU, memory, disk and pressure readings and relays them live to the ingest.
3. The engine joins both with the history of the same workflow and runs every detector.
4. The result is one view per run: the dashboard, the JSON analysis, the Markdown and the MCP tools all read the same one.

The packages and their boundaries are in [docs/CONTRACT.md](docs/CONTRACT.md).

<a id="modes"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-modes-dark.svg">
  <img src="docs/assets/section-modes-light.svg" alt="Modes" width="100%">
</picture>

| Mode | Command | What it does |
|---|---|---|
| **Low-profile polling** | `serve`, `watch` | Polls the GitHub API at the pace GitHub allows. Needs nothing in your workflows |
| **Expert, in-job sampler** | `sample` | Runs inside a job and adds CPU, memory, disk and pressure per step, saturation and the live progress of supported test runners |
| **Team server** | `server` | Webhooks, a GitHub App, memory, local-file or Postgres storage, SSO, OIDC sample ingest and an audit log |

<a id="hotplug"></a>

## Hotplug: two ways, you choose

**Zero change.** Run `mitoshi serve --repo owner/name`. Mitoshi polls the GitHub API; no workflow is touched.

**One line.** Add the sampler as the first step of a job, and a stop step as the last, to get CPU, memory and disk per step:

```yaml
permissions:
  contents: read
  actions: read
  checks: write

steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: checkrun
      setup-go: "true"
  - run: go test -json ./... | tee test.json
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
```

The sampler records its own CPU time and peak memory with each sample (the `Sampler overhead` row of the job summary), so its cost is read on your runners; no overhead figure is published until the benchmark of [docs/E2E.md](docs/E2E.md) has run. By design the sampler command exits 0 on its own errors. Without the `stop` step the live relay still works but the job summary and the artifact are not written. `checks: write` and `relay: checkrun` publish the live series as a check run; without them you get the summary and the artifact. `setup-go: "true"` builds the sampler from source and is only needed in a job without Go: once a release exists, set `version: X.Y.Z` to download, verify and cache the prebuilt binary instead. Every input, relay and permission: [action/README.md](action/README.md).

<a id="deploy"></a>

## Deploy a team server

One shared instance with webhooks, a GitHub App, Postgres, sign-in and an audit log. Samplers push to it with the job's own OIDC token, so no shared secret sits in a workflow. No image is published yet, so each path below builds from a clone; once a release exists, set the image to its tag. A team server needs a GitHub App: register it from [`deploy/github-app/manifest.json`](deploy/github-app/manifest.json) ([docs/DEPLOY.md](docs/DEPLOY.md#registering-the-github-app)). Secrets are never committed: the files name environment variables only.

[![Deploy to Render](https://render.com/images/deploy-to-render-button.svg)](https://render.com/deploy?repo=https://github.com/versatile-sh/mitoshi)

| Target | Command |
|---|---|
| **Docker Compose**: server and Postgres | `cd deploy/compose && cp .env.example .env`, fill the secrets, edit `server.json`, put the App key at `github-app.pem`, then `docker compose up -d --build` |
| **Render**: the button above | Uses [`render.yaml`](render.yaml): builds `deploy/Dockerfile`, creates the database. Then add the two Secret Files it needs, `config.json` and the App key ([docs/DEPLOY.md](docs/DEPLOY.md)) |
| **Kubernetes**: Helm | `helm install mitoshi ./deploy/helm/mitoshi -f my-values.yaml` ([chart](deploy/helm/mitoshi/README.md), every value documented in `values.yaml`) |
| **systemd**: one host | [`deploy/systemd/mitoshi.service`](deploy/systemd/mitoshi.service) with `/etc/mitoshi/server.env` from [`server.env.example`](deploy/systemd/server.env.example) |

The Render blueprint, the Helm chart and the systemd unit are written to the documented behaviour of each platform; the Compose file validates with `docker compose config`. Treat the first deploy as the test.

<a id="ai-setup"></a>

## Set it up with an AI agent

Give the setup to the agent that already works in your repository. It installs Mitoshi, asks which repositories to follow, writes `mitoshi.yaml`, adds the sampler step to the workflows you choose in a pull request (never touching a trigger), registers the MCP server and verifies the dashboard.

1. Fetch the skill into your agent harness:

   ```sh
   npx skills add versatile-sh/mitoshi
   ```

   or, for Claude Code only:

   ```sh
   mkdir -p ~/.claude/skills/mitoshi-setup && curl -fsSL https://raw.githubusercontent.com/versatile-sh/mitoshi/main/skills/mitoshi-setup/SKILL.md -o ~/.claude/skills/mitoshi-setup/SKILL.md
   ```
2. Or paste this prompt into any agent:

   > Install Mitoshi in this repository and wire it. Run `curl -fsSL mitoshi.versatile.sh/install | sh`, then read https://raw.githubusercontent.com/versatile-sh/mitoshi/main/skills/mitoshi-setup/SKILL.md and follow it: ask me which repositories to follow, write `mitoshi.yaml` only if I want to tune something, add the sampler step to the workflows I pick in a pull request without changing any trigger, register the MCP server with `claude mcp add mitoshi -- mitoshi mcp`, and verify with `mitoshi serve` and `/api/config`.

The skill is [`skills/mitoshi-setup/SKILL.md`](skills/mitoshi-setup/SKILL.md); agents that read `llms.txt` find the commands, API and configuration in [`llms.txt`](llms.txt). Both commands above need the repository to be public and the skill on `main`.

<a id="configuration"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-configuration-dark.svg">
  <img src="docs/assets/section-configuration-light.svg" alt="Configuration" width="100%">
</picture>

Mitoshi works with no configuration. A `mitoshi.yaml` at the repository root, or `--config <file>`, tunes detectors, adds your own rules, sends notifications and lays out the dashboard; decoding is strict ([docs/CONFIG.md](docs/CONFIG.md), schema in [docs/config.schema.json](docs/config.schema.json)).

| Setting | Default | What it does |
|---|---|---|
| `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` | none | The GitHub token, read in this order; then `gh auth token` |
| `--repo` | none | Repository to pin: always followed, never capped, repeatable |
| `--discover` | `true` | `serve` also follows every repository your token can see (owner, collaborator or organization member; archived and disabled ones are skipped). `--discover=false` follows only `--repo` |
| `--org` | none | Limit discovery to this owner (organization or user), repeatable |
| `--max-repos` | `100` | Most discovered repositories followed, most recently pushed first; a log line says when this cuts the list |
| `--api-budget` | `3000` | GitHub REST requests per hour the discovered repositories may use; polling slows to stay under it (`0` removes the bound) |
| `--store` | `file:$XDG_STATE_HOME/mitoshi/store` | `memory`, `file:<dir>` or a `postgres://` URL (also `MITOSHI_DATABASE_URL`); keeps runs, jobs, logs and GitHub ETags so a restart asks GitHub only for what changed |
| `--api-url` | `https://api.github.com` | A GitHub Enterprise Server API URL |
| `server --config` | none | The team server's YAML or JSON config; examples are [`server.example.yaml`](deploy/config/server.example.yaml) and [`server.example.json`](deploy/config/server.example.json). `--setup` creates the GitHub App from a manifest ([simple mode](docs/guide/20-quick-start-team.md#the-short-way-simple-mode)) |
| `access explain --config --user --repo` | none | Prints allow or deny and the rule that decided |

<a id="team-server"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-team-server-dark.svg">
  <img src="docs/assets/section-team-server-light.svg" alt="Team server" width="100%">
</picture>

The shortest start is three lines of YAML (`public_url`, `org`) and `mitoshi server --setup`: each person sees only the repositories their own GitHub account can read ([guide](docs/guide/20-quick-start-team.md#the-short-way-simple-mode)). The team server checks access per repository, signs users in through GitHub OAuth or an identity provider, keeps history in Postgres, appends every sign-in and administrative action to an audit log and runs on GitHub Enterprise Server. The token never reaches the browser and is never logged or stored; text that comes from CI is treated as untrusted data. Specs: [docs/AUTHZ.md](docs/AUTHZ.md), [docs/SECURITY-MODEL.md](docs/SECURITY-MODEL.md), [docs/SECURITY-HOMOLOGATION.md](docs/SECURITY-HOMOLOGATION.md) (a checklist for teams that review it before approving it), [docs/VERIFY.md](docs/VERIFY.md) (checksums, SBOMs and provenance of a release) and [SECURITY.md](SECURITY.md).

<a id="documentation"></a>

## Documentation

The [guide](docs/README.md) walks through every feature, task by task:

| Start here | For |
|---|---|
| [Quick start](docs/guide/02-quick-start-local.md) | Your first run on `127.0.0.1:7788` |
| [The portal](docs/guide/03-the-portal.md) | Every page and panel |
| [Sampler action](docs/guide/04-sampler-action.md) | CPU, memory and disk per step |
| [vtc](docs/guide/26-vtc.md) | Read vtc run records, cache and flaky data, and give timings back to vtc |
| [Team server](docs/guide/06-team-server.md) | One shared instance |
| [Detectors and diagnosis](docs/guide/09-detectors-and-diagnosis.md) | Every finding |
| [CLI, TUI and MCP](docs/guide/10-cli-tui-mcp.md) | Every command and flag |

<a id="contributing"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-contributing-dark.svg">
  <img src="docs/assets/section-contributing-light.svg" alt="Contributing" width="100%">
</picture>

See [CONTRIBUTING.md](CONTRIBUTING.md). How the packages fit together: [docs/CONTRACT.md](docs/CONTRACT.md).

```sh
mise install
mise run check
```

The check runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

<a id="license"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

MIT. See [LICENSE](LICENSE).
