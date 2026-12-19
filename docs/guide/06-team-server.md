# Team server

`mitoshi server --config config.yaml` (or `.json`) runs one shared instance. The fastest start is [simple mode](20-quick-start-team.md#the-short-way-simple-mode): `public_url`, `org` and `mitoshi server --setup`. It receives GitHub webhooks, acts as a read-only GitHub App, keeps history in storage, signs people in, checks access per repository and appends every sign-in and administrative action to an audit log. Samplers push to it with the job's own OIDC token, so no shared secret sits in a workflow.

The full reference with every command is [DEPLOY.md](../DEPLOY.md). This page is the short path.

## Config file

```json
{
  "listen": ":7788",
  "public_url": "https://actions.example.org",
  "trusted_proxies": ["10.0.0.0/8"],
  "store": "postgres://mitoshi_owner@postgres:5432/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app",
  "repos": ["example-org/example-repo"],
  "retention_days": { "samples": 30, "analyses": 365 },
  "github": {
    "api_url": "https://api.github.com",
    "app_id": 123456,
    "private_key_file": "/run/secrets/github-app.pem",
    "installation_id": 7890123,
    "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
    "client_id": "Iv1.0000000000000000",
    "client_secret_env": "MITOSHI_CLIENT_SECRET"
  },
  "session_key_env": "MITOSHI_SESSION_KEY",
  "oidc": { "issuer": "https://token.actions.githubusercontent.com", "audience": "mitoshi" },
  "actions_config": "/etc/mitoshi/mitoshi.yaml"
}
```

The file is JSON or YAML (the same subset as `mitoshi.yaml`, decoded strictly: an unknown key or a wrong type is reported as `server.yaml:LINE: message`). Secrets are never in the file. It names the environment variable (`*_env`) or a file path (`private_key_file`, `webhook_secret_file`, `client_secret_file`, `session_key_file`; set one of the two for each secret). `github.installation_id` may be omitted when `org` is set: the server finds the installation on that organization at start. The variable names are yours to choose; `session_key_env` must hold at least 32 random bytes. A complete example is `deploy/config/server.example.json`.

| Key | Meaning |
|---|---|
| `listen`, `public_url` | Bind address and external HTTPS URL (OAuth callbacks) |
| `tls_cert`, `tls_key` | Serve TLS directly; leave empty behind a TLS proxy |
| `trusted_proxies` | CIDRs whose `X-Forwarded-*` headers are believed |
| `store` | `memory`, `file:<dir>` or a `postgres://` URL |
| `org` | Simple mode: one organization or a list; shorthand for `repos: ["<org>/*"]` plus `discover.orgs` |
| `repos` | Repositories (or owners) the server accepts events for |
| `access` | `default_role` (`viewer` by default, `maintainer`, `none`) and `admins` (GitHub logins) when there is no policy file or binding |
| `setup` | `secrets_dir` where first-run setup keeps the secrets GitHub returns |
| `discover` | Per-person repository discovery, on unless `enabled` is `false`; see [Repository discovery](#repository-discovery) |
| `retention_days` | `samples` (default 30) and `analyses` (default 365) |
| `github` | API URL, App id and key, installation id, webhook secret, OAuth client |
| `oidc` | Issuer and audience that sampler tokens must carry; the action input `audience` must equal it (default `mitoshi`) |
| `identity`, `policy_file` | Sign-in provider and access policy: [auth and access](07-auth-and-access.md) |
| `actions_config` | Path of a `mitoshi.yaml` for [detectors, rules and sinks](08-configuration.md) |

## Storage

| Store | Use | Notes |
|---|---|---|
| `memory` | trials | Gone on exit |
| `file:<dir>` | one host | Append-only JSONL, files `0600`; one process per directory |
| `postgres://...` | teams | Postgres 14 or newer. Forward-only migrations run at start under an advisory lock. Row-level security per owner. Add `mitoshi_role=mitoshi_app` to the DSN, give it no password and set `PGPASSWORD` |

## Webhooks and the GitHub App

`deploy/github-app/manifest.json` is the App manifest. Its permissions are read-only (actions, checks, metadata, pull requests) and its events are `workflow_run`, `workflow_job` and `check_run`.

1. Copy the manifest and replace the placeholder URL with your `public_url`.
2. Create the App from it and generate a private key.
3. Set the webhook URL to `<public_url>/api/webhook` and a long random secret.
4. Install the App on the organization and note the installation id.

Every delivery is checked by HMAC.

## Deploy

| Target | How |
|---|---|
| Docker Compose | In `deploy/compose`, fill `server.env`, `postgres.env`, `server.json` and `github-app.pem`, then `docker compose up -d`. It binds `127.0.0.1`; put a TLS proxy in front |
| Helm | `helm install mitoshi deploy/helm/mitoshi -f my-values.yaml`. Secrets are referenced by name only (`secrets.envSecretName`, `secrets.privateKeySecretName`) |
| systemd | Binary at `/usr/local/bin/mitoshi`, config in `/etc/mitoshi/`, unit `deploy/systemd/mitoshi.service` |

Check it:

```sh
curl -fsS https://actions.example.org/healthz
```

`GET /metrics` serves Prometheus text. For GitHub Enterprise Server set `github.api_url` to `https://<ghes-host>/api/v3` and `oidc.issuer` to `https://<ghes-host>/_services/token`.

## Samplers pushing to the server

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://actions.example.org
```

## Backups and upgrades

Postgres is the only state: run `pg_dump -Fc` on a schedule. To upgrade, back up, roll out the new image or binary (migrations run at start) and check `/healthz`. Details are in [DEPLOY.md](../DEPLOY.md).

## Repository discovery

Each signed-in person sees exactly the repositories their own GitHub identity can read, inside the `repos` allowlist. With a GitHub token in the session (GitHub sign-in, or an OIDC session linked to GitHub) the server lists `GET /user/repos` with that person's token, keeps the answer 5 minutes per person, and starts following the allowed repositories it did not follow yet. A repository the person cannot read on GitHub is never listed and answers `404`, even when the server follows it for someone else. Roles and policy still apply on top.

```json
"discover": {"enabled": true, "orgs": ["acme"], "max_repos": 100, "api_budget": 3000}
```

| Key | Effect |
|---|---|
| `enabled` | `false` turns discovery off; the server follows only what `repos` names |
| `orgs` | Limit discovery to these owners; empty means every owner `repos` allows |
| `max_repos` | Cap of discovered repositories per person, most recently pushed first (default 100, at most 200) |
| `api_budget` | REST requests per hour the followed repositories may use; polling slows to stay under it (default 3000, `0` removes the bound) |

A discovered repository must also match `repos`: discovery never widens the allowlist. When the session has no GitHub token (an OIDC session that is not linked), `GET /api/config` reports `"discovery": "rbac-only"` and the person sees the followed repositories filtered by roles and policy. `"discovery": "github"` means the list comes from GitHub; `"off"` means it is disabled. Followed repositories stay followed until restart.
