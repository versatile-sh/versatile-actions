# Quick start (team)

Run one shared Mitoshi for an organization: a team server with Postgres, a read-only GitHub App, sign-in and webhooks. This is the shortest path with Docker Compose. Other targets (systemd, Helm, Render) are in [Deploy Mitoshi](../DEPLOY.md); the full key list is in the [team server guide](06-team-server.md).

For one person on one machine use the [local quick start](02-quick-start-local.md) instead.

## The short way: simple mode

Three lines of YAML, one command, one sign-in. Each person then sees only the repositories their own GitHub account can read in your organization. There is no policy file and there are no bindings to write.

```yaml
public_url: https://mitoshi.acme.com
org: acme
```

Save it as `server.yaml`, set `MITOSHI_STORE` or add `store:` for Postgres when you want history to survive restarts, then run:

```sh
mitoshi server --config server.yaml --setup
```

The command prints a one-time setup URL on stderr (valid for one hour, unguessable). Open it, choose the organization or your user as the owner of the new GitHub App, and approve it on GitHub. GitHub hands the App id, private key, OAuth client and webhook secret straight to the server: nothing is pasted by hand. They are written to a `secrets/` directory next to the file (`setup.secrets_dir` moves it; directory `0700`, files `0600`, never logged), and `server.yaml` is updated with the non-secret fields and the paths. Then install the App on the organization (the page links to it) and restart `mitoshi server --config server.yaml`.

You can also skip `--setup`: a config with no `github.app_id` and no `github.client_id` starts the setup by itself.

What simple mode gives you:

| Setting | Default | Meaning |
|---|---|---|
| `org` | none | One organization or a list. Shorthand for `repos: ["acme/*"]` plus `discover.orgs: ["acme"]` |
| `access.default_role` | `viewer` | Role of every signed-in person: `viewer`, `maintainer` or `none` (deny everyone except `access.admins`) |
| `access.admins` | none | GitHub logins that get `admin` (Settings, Access and the audit log) |

GitHub read permission stays the ceiling: a person who cannot read a repository on GitHub gets `404` for it, whatever the role. `viewer` reads runs, samples and analyses; set `default_role: maintainer` to also allow exports and the assistant. When a person sees nothing, `GET /api/config` says why in `empty_reason` ([contract](../CONTRACT.md)) and the portal shows a matching empty state.

Ask why one person can or cannot read one repository:

```sh
mitoshi access explain --config server.yaml --user alice --repo acme/web
```

It prints allow or deny and the rule that decided. With a GitHub App configured it also asks GitHub for the person's permission on the repository; otherwise it says that step was not checked.

Companies with an identity provider keep using bindings and policy files: [auth and access](07-auth-and-access.md). The rest of this page is the full path with Docker Compose, Postgres and a hand-registered App.

## You need

- A host that can run Docker Compose and a public HTTPS URL for it. The Compose file binds `127.0.0.1`, so put a TLS proxy in front.
- Owner rights on the GitHub organization, to create and install an App.
- A checkout of this repository, or its `deploy/` directory.

## 1. Register the GitHub App

`deploy/github-app/manifest.json` is the App manifest. Its permissions are read-only. Copy it, replace the placeholder URLs with your public URL and create the App from it on GitHub. Then:

1. Generate a private key and keep it as `github-app.pem`.
2. Set the webhook URL to `https://<your-host>/api/webhook` and a long random secret.
3. Install the App on the organization and note the installation id.

Details: [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).

## 2. Fill the configuration

```sh
cd deploy/compose
cp .env.example .env
```

Put the secrets in `.env`: `POSTGRES_PASSWORD`, `MITOSHI_WEBHOOK_SECRET`, `MITOSHI_CLIENT_SECRET` and `MITOSHI_SESSION_KEY` (at least 32 random bytes, for example from `openssl rand -hex 32`). Secrets never go in `server.json`; the file only names the variables.

In `server.json` set `public_url`, `github.client_id` and `repos` (the repositories or owners the server may follow). To read through the App, add `app_id`, `installation_id` and `"private_key_file": "/run/secrets/github-app.pem"` under `github`, make the key readable by uid 65532 and start with the key override:

```sh
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

Without an App key, `docker compose up -d` starts the server with the placeholders only.

## 3. Check it

```sh
curl -fsS https://<your-host>/healthz
curl -fsS https://<your-host>/readyz
```

`/healthz` is liveness and never touches the database. `/readyz` pings Postgres. Migrations run at start.

## 4. Sign in and look

Open `https://<your-host>`. With GitHub sign-in, each person sees the repositories their own GitHub account can read inside the `repos` allowlist ([repository discovery](06-team-server.md#repository-discovery)). Roles and policy apply on top: [auth and access](07-auth-and-access.md).

Open **Settings, Integrations**. Each followed repository shows whether it is fed by webhook or by polling and when the last delivery arrived; see [data sources](22-data-sources.md). A Webhook state confirms the App and the secret are right.

## 5. Add the sampler

Samplers push to the server with the job's own OIDC token, so no shared secret sits in a workflow.

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://<your-host>
```

The action input `audience` must equal `oidc.audience` of the server (default `mitoshi`). More in [the sampler](04-sampler-action.md).

## Next

- Use a managed database and more replicas: [Deploy Mitoshi](../DEPLOY.md).
- Set up single sign-on and roles: [auth and access](07-auth-and-access.md).
- Review what is stored and for how long: [security model](../SECURITY-MODEL.md) and [audit and governance](../GOVERNANCE.md).
