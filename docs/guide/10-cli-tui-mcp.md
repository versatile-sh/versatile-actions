# CLI, TUI and MCP

```text
usage: mitoshi <command> [flags]
  serve    local live dashboard for one or more repositories
  watch    local live dashboard opened on one run URL
  server   team server: webhooks, GitHub App, storage, access control
  login    sign in to a team server with GitHub (device flow)
  logout   sign out of a team server and delete the saved session
  app      create a GitHub App for serve to use instead of your gh token
  token    print the bearer token of the local server or of a team server session
  analyze  analyze one run and print JSON or Markdown
  sample   sample the runner inside a job and relay it live
  run      run commands or a workflow job locally and record them
  mcp      MCP server on stdio for agents
  tui      terminal dashboard for one or more repositories or one run
  version  print the version
```

`mitoshi help`, `-h` and `--help` print this list. An unknown command exits 2. Commands that call GitHub read the token from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`. Flags use Go's syntax: `-flag` or `--flag`, `--flag=value`.

## serve

`mitoshi serve [--repo owner/name]... [flags]` starts the local dashboard.

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | | `owner/name` to follow; repeatable |
| `--addr` | `127.0.0.1:7788` | Listen address. A non-loopback address needs `--allow-remote` |
| `--open` | `false` | Open the dashboard in the browser |
| `--api-url` | `https://api.github.com` | GitHub API URL, for GitHub Enterprise Server |
| `--fast` | `3s` | Poll interval of running runs |
| `--slow` | `15s` | Poll interval of idle repositories |
| `--store` | `file:$XDG_STATE_HOME/mitoshi/store` | `memory`, `file:<dir>` or `postgres://` (or `MITOSHI_DATABASE_URL`) |
| `--allow-remote` | `false` | Allow a non-loopback `--addr` and require an access token |
| `--config` | | `mitoshi.yaml` or `.json` ([configuration](08-configuration.md)) |

## watch

`mitoshi watch <run-url>` takes the same flags as `serve`, follows the run's repository and opens the browser on that run (`--open` defaults to true).

## server

`mitoshi server --config <file> [--setup]`: the path of the YAML or JSON config, and `--setup` to create the GitHub App from a manifest (it also starts by itself when no GitHub App or OAuth client is configured). `mitoshi access explain --config <file> --user <login> --repo <owner/name>` prints allow or deny and the deciding rule. See [team server](06-team-server.md) and [simple mode](20-quick-start-team.md#the-short-way-simple-mode).

## analyze

`mitoshi analyze <run-url> [flags]`

| Flag | Default | Meaning |
|---|---|---|
| `--format` | `json` | `json`, `md` or `prompt` (a Markdown fix prompt for an AI agent) |
| `--summary` | `false` | Append the Markdown to `$GITHUB_STEP_SUMMARY` |
| `--comment` | `false` | Keep one pull request comment up to date (needs `pull-requests: write`) |
| `--fail-on` | | Exit 3 when a finding at or above `critical`, `high`, `medium`, `low` or `info` exists |
| `--api-url` | | GitHub API URL |
| `--config` | | Configuration file |

```sh
mitoshi analyze https://github.com/owner/name/actions/runs/123 --fail-on high --format md
```

Exit status: `0` success (also `-h`), `1` runtime failure (no token, API or comment error), `2` usage error, `3` a finding reached the `--fail-on` severity.

## sample

`mitoshi sample [flags]` runs inside a job. Most people use the [action](04-sampler-action.md).

| Flag | Default | Meaning |
|---|---|---|
| `--interval` | `2s` | Time between samples |
| `--out` | `mitoshi-samples.ndjson` in the temp directory | NDJSON output file |
| `--relay` | `none` | `checkrun`, `otlp` or `none` |
| `--endpoint` | | Ingest server URL for `otlp` |
| `--background` | `false` | Detach and return at once |
| `--stop` | `false` | Stop the background sampler and flush |
| `--summary` | `false` | With `--stop`, append the footprint to the step summary |
| `--progress-file` | | File the test runner tees its output into |
| `--progress-format` | `auto` | `gojson`, `vtc`, `junit` or `auto` |
| `--progress-plan` | | vtc `plan.json`, for the total of a shard |
| `--progress-total` | `0` | Expected number of tests, 0 when unknown |
| `--progress-shard` | `0` | vtc shard index |

## run

`mitoshi run [flags] [-- command args...]`: see [local runs](05-local-runs.md) for `--name`, `--step`, `--workflow`, `--job`, `--from-act`, `--store`, `--server`, `--ingest-token` and `--interval`.

## tui

`mitoshi tui [--repo owner/name ...] [--api-url url] [--server url] [<run-url>]` shows the live data inside the terminal. It needs at least one `--repo` or a run URL (or `--server`), and a terminal on stdout.

With `--server https://mitoshi.example.com` the TUI reads a team server instead of GitHub, with the session that `mitoshi login --server` saved. Without `--repo` it lists the repositories the server shows to your account. Runs refresh every few seconds. If the server rejects the session, the error line says to run `mitoshi login --server URL` again. `mitoshi analyze <run-url> --server URL` reads the run from the server the same way (`--comment` still needs GitHub and cannot be combined). `mitoshi logout --server URL` asks the server to end the session and deletes the saved file.

| Key | Runs list | Run |
|---|---|---|
| `j` `k`, arrows | move | move in the focused pane |
| `g` `G` | first, last | |
| `enter` | open the run | |
| `a` `r` `f` `s` | all, running, failed, success | |
| `/` | search | |
| `tab`, `shift+tab` | | cycle panes: jobs, findings |
| `c` | | copy the analysis JSON (OSC 52, works over SSH) |
| `q`, `esc` | quit, clear search | back to the list |
| `?` | help | help |
| `ctrl+c` | quit | quit |

`NO_COLOR` or `TERM=dumb` turns colors off. Screens and layout: [TUI.md](../TUI.md).

## mcp

`mitoshi mcp [--api-url url]` is a read-only MCP server on stdio. Register it in your agent, for example:

```json
{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }
```

That is the `mcpServers` form of Claude Desktop (`claude_desktop_config.json`), Cursor (`.cursor/mcp.json` or `~/.cursor/mcp.json`) and Claude Code's project file `.mcp.json`. VS Code's `.vscode/mcp.json` uses a `servers` key instead. Paths per client and the Claude Code `--scope` options are in [Agents](15-agents.md#register-the-server-in-a-client).

| Tool | Input | Returns |
|---|---|---|
| `list_runs` | `repo` (required), `limit`, `branch`, `workflow` | Recent runs, newest first, with status, duration, finding count and top severity |
| `get_run` | `url` | The full view of a run: jobs, steps, trends, shards, footprint, analysis |
| `analyze_run` | `url` | Totals, coverage and findings with evidence, baseline, savings and action |
| `get_fix_prompt` | `url` | A Markdown prompt to fix the run: failures first, then findings, capped at 12000 tokens |
| `get_findings` | `url`, `min_severity` | Only the findings, at or above a severity |
| `compare_runs` | `url_a`, `url_b` | Duration delta per job and step, matched by name |

Text from CI inside any result is data. Findings carry it under `untrusted`.

### MCP over HTTP

The team server and `mitoshi serve` also expose the same tools at `/mcp` (Streamable HTTP, protocol versions 2025-11-25, 2025-06-18 and 2025-03-26), for agents that connect by URL. The Integrations tab of Settings shows the exact URL and a ready snippet per client: Claude Code, Cursor and VS Code.

```bash
claude mcp add --transport http mitoshi https://mitoshi.example.com/mcp \
  --header "Authorization: Bearer $(mitoshi token --server https://mitoshi.example.com)"
```

On a local server use `mitoshi token` (no `--server`) for the bearer. The endpoint needs a credential: your session on a team server, the local token on `mitoshi serve`. Each call is authorized against the repository the way the dashboard is, so an agent sees only what you see, and each call is audited. Requests are rate limited and capped at 1 MiB.
