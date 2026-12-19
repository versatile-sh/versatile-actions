# Sign-in, providers and bindings

This page is about who you are and which role you get. What a role may do, and the policy file, are in [AUTHZ.md](AUTHZ.md). The HTTP surface is in [CONTRACT.md](CONTRACT.md).

## Two modes

| Mode | Identity | Login screen |
| --- | --- | --- |
| `mitoshi serve` (local) | The GitHub token the binary already uses for the API (`MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`). The GitHub login behind it is read once at start and shown in the sidebar footer | None. The token never leaves the binary and the server listens on loopback |
| `mitoshi server` (team) | GitHub OAuth in the browser (PKCE), GitHub device flow in the terminal, or any OIDC provider | A page at `#/login` with one button per provider. Any `401` from the API sends the browser there |

Repository visibility always mirrors GitHub. Every endpoint that names a repository (`overview`, `runs`, `run`, `prs`, `pr`, `trends`, `run/logs`, `run/diagnosis`, `run/graph`, `run/analysis`, `run/samples`, `stream`) asks GitHub, with the person's own token, whether they can read it, and then asks the policy. `GET /api/config` lists only the repositories the caller may read, and none when signed out. With `discover` on, the list also holds the allowed repositories the caller's GitHub token can see ([guide](guide/06-team-server.md#repository-discovery)).

## Simple mode (no bindings)

With GitHub sign-in and no `policy_file`, `policy` or `auth.bindings`, nobody has to be bound to anything. Every person who signs in gets `access.default_role` (default `viewer`) and sees exactly the repositories of the configured `org` or `repos` that their own GitHub token can read. `access.admins` lists GitHub logins that also get `admin`.

```yaml
public_url: https://mitoshi.acme.com
org: acme
access:
  default_role: viewer
  admins: [alice]
```

| `default_role` | Effect |
| --- | --- |
| `viewer` (default) | Read runs, samples and analyses |
| `maintainer` | Also export and use the assistant |
| `none` | Deny everyone except the admins; restores deny-all |

GitHub read permission is the ceiling in every case. Simple mode turns itself off as soon as a policy, an inline policy, bindings, an OIDC provider or `identity.provider: oidc` is configured; those keep the deny-by-default rules below. The roles of simple mode are held on the session at sign-in; changing `access` needs a restart. `mitoshi access explain --config <file> --user <login> --repo <owner/name>` prints the verdict and the deciding rule.

## Providers

```json
{
  "github": {"client_id": "Iv1.abc", "client_secret_env": "MITOSHI_GITHUB_SECRET"},
  "auth": {
    "providers": [
      {"kind": "github"},
      {"id": "okta", "kind": "okta", "tenant": "acme.okta.com", "client_id": "0oa1", "client_secret_env": "MITOSHI_OKTA_SECRET"},
      {"id": "entra", "kind": "entra", "tenant": "11111111-2222-3333-4444-555555555555", "client_id": "c3", "client_secret_env": "MITOSHI_ENTRA_SECRET"},
      {"id": "corp", "kind": "oidc", "issuer": "https://idp.acme.com", "client_id": "mitoshi", "client_secret_env": "MITOSHI_CORP_SECRET", "groups_claim": "roles", "display_name": "Acme SSO"}
    ]
  }
}
```

Several providers can be active at once. The login page lists them as buttons, in config order.

| Field | Meaning |
| --- | --- |
| `id` | 1 to 32 of `a-z 0-9 -`. Defaults to the kind. `github` and `idp` are reserved for the GitHub provider and the legacy `identity` block |
| `kind` | `github`, `oidc`, or a preset: `okta`, `keycloak`, `entra`, `google` |
| `issuer` | HTTPS issuer. Required for `oidc`; for a preset it is derived from `tenant` unless you set it |
| `tenant` | Preset input. `okta`: the Okta domain (`acme.okta.com`). `keycloak`: host and realm path (`sso.acme.com/realms/acme`). `entra`: the tenant id; `common`, `organizations` and `consumers` are refused. `google`: not used |
| `client_id`, `client_secret_env` | The confidential client at the provider. The secret is the **name** of an environment variable; a value that is not an uppercase variable name is refused at start |
| `scopes` | Must contain `openid`. Default `openid email profile` (plus `groups` for `okta`) |
| `groups_claim` | Claim with the groups, a list or a string. Default `groups` |
| `display_name` | Button label. Defaults to the product name |

Presets only fill in defaults; every field can be overridden. Google sends no groups, so bind Google people with `email_domain`. Entra does not send `email_verified` for most tenants, so bind Entra people with groups.

The `github` entry takes its OAuth app from the top-level `github` section and accepts only `id`, `kind`, `display_name` and extra `scopes`. With no `auth.providers` the server behaves as before: GitHub, or the single `identity` provider. Using `auth.providers` together with `identity.provider: "oidc"` is refused.

Every OIDC provider needs two redirect URIs registered: `<public_url>/auth/callback/<id>` at the provider, and `<public_url>/auth/link/callback` at the GitHub OAuth app, because an OIDC session must be linked to one GitHub login before any repository is served ([AUTHZ.md](AUTHZ.md#sign-in-and-link)). GitHub itself uses `<public_url>/auth/callback`.

## Bindings

A binding gives one role to everyone who matches one condition at one provider.

```json
{
  "auth": {
    "bindings": [
      {"provider": "github", "github_team": "acme/platform", "role": "admin"},
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "engineering", "role": "maintainer", "repos": "acme/*"},
      {"provider": "google", "email_domain": "acme.com", "role": "viewer", "repos": ["acme/web", "infra-*"]}
    ],
    "bindings_file": "/var/lib/mitoshi/bindings.json"
  }
}
```

| Field | Meaning |
| --- | --- |
| `provider` | A provider id |
| exactly one of `group`, `github_team`, `github_org`, `email_domain` | `group`: exact, case-sensitive IdP group. `github_team`: `org/team-slug`, case-insensitive. `github_org`: organization login. `email_domain`: exact domain of a **verified** email; GitHub emails are never treated as verified |
| `role` | `viewer`, `maintainer`, `admin` or `auditor` ([AUTHZ.md](AUTHZ.md#policy-file)) |
| `repos` | Optional glob or list of globs. With a `/` it is matched against `owner/name`, without it against the name only. Omitted means every repository |

Rules:

- A person gets the roles of **all** matching bindings. The highest of viewer, maintainer and admin is shown as their role; `auditor` is separate.
- No match means no access: the sign-in is refused with `no_access` and audited as `login.denied`. The default answer stays no.
- GitHub teams and organizations are read with the person's own token (`read:org` is requested automatically when bindings are on).
- With a GitHub App client id (`Iv1.`), `scope` is ignored: team bindings need the App's organization Members read permission, organization bindings need Organization read.
- An OIDC binding on `github_team` or `github_org` is evaluated after the GitHub link, so the person passes the provider sign-in first and is refused at the link when nothing matches.
- Bindings feed the same engine as [AUTHZ.md](AUTHZ.md): they become the roles of the subject. With a `policy_file`, its rules decide (write `subject.roles` rules, and any deny rule wins). With bindings and no policy file, each role simply allows its actions on every repository the binding covers.
- GitHub read access is still required for every repository. A binding never opens a repository GitHub hides from that person.

### Session refresh

Bindings are evaluated at sign-in and again at most every 5 minutes on the next request, and at once when an admin edits the bindings. A refresh re-reads the GitHub organizations and teams with the stored token and re-resolves every binding:

| Outcome | Result |
| --- | --- |
| Still matches | The session continues with the new roles |
| No binding matches any more | The session is dropped, the permission cache of that person is purged and `session.revoked` is audited; the next request is `401` |
| GitHub says the token is no longer valid (`401`) | Same as above |
| GitHub is unreachable or rate limited | The session keeps its last membership for another interval; bindings edited meanwhile are still applied to it |

Group changes at an OIDC provider only take effect at the next provider sign-in (at most 12 h), or at once through SCIM deprovisioning ([AUTHZ.md](AUTHZ.md#scim-deprovisioning-optional)).

### Session lifetime, rotation and logout

```json
{
  "session": {"ttl_minutes": 480, "idle_minutes": 30}
}
```

| Setting | Meaning |
| --- | --- |
| `session.ttl_minutes` | Absolute lifetime of a session, 5 to 10080 minutes. Default 720 (12 hours). An OIDC session also never outlives the identity provider's authentication time plus 12 hours |
| `session.idle_minutes` | A session with no request for this long ends. Default 0 (off). It cannot exceed `ttl_minutes` |

A sign-in always creates a new session id and destroys the session the browser presented. When a refresh changes the person's roles (a binding edit, a team change), the session id is replaced and the new cookie is sent with that response; the old cookie keeps working for 2 minutes so requests already in flight finish, then it is dead. Sessions used as a bearer value (the terminal) keep their id. `POST /auth/logout`, an admin revoke, SCIM deprovisioning and a lost membership delete the session on the server; open event streams end at their next ping.

### Shared state (`platform.mode: ha`)

`platform.mode: single` (default) keeps sessions, pending sign-ins, identity links, revocation tombstones, MCP sessions, device flows and webhook de-duplication in the process. `platform.mode: ha` needs a `postgres://` store and keeps all of them in Postgres (migration `0012_identity_state.sql`, row-level security forced, system tenant only), so a restart signs nobody out and several replicas serve the same sessions.

- Ids are stored as SHA-256 hashes. The GitHub token is sealed with AES-256-GCM under a key derived (HKDF) from `session_key_env`, bound to the row; `platform.session_key_previous_env` names the previous key while the session key rotates. No plaintext token or session id is in a table.
- A replica caches a session for at most 5 seconds. Logout, an admin revoke, SCIM deprovisioning, a lost membership and a role change delete or replace the row and publish the id on the platform bus (`state.*` events) (the id hash only, always a hint): the other replicas drop it at once, and when the notification is lost the cache bound is the worst case, so a revoked session works for at most 5 seconds on another replica.
- Revocation tombstones are always written: an admin revoke by subject keeps 10 minutes, SCIM deprovisioning keeps 30 days; a sign-in checks the subject and the lower-cased email.
- If the membership refresh fails with anything but `401`, the session keeps its last membership, the next try is 30 seconds later, and after 30 minutes without a successful refresh the session is dropped.
- A store failure while loading a session or a tombstone fails closed (`401`/`503`); only webhook de-duplication fails open, because GitHub redelivers.
- The MCP session cap (256) is enforced in SQL under an advisory lock; device-flow polling is gated by one atomic update, so replicas never poll GitHub twice inside the interval. A janitor on every replica sweeps expired rows each minute.

Every unsafe request that carries the session cookie must come from the server's own origin; a request without a matching `Origin` header is refused with `403` and audited as `csrf.denied`. Sign-in endpoints are limited to 2 requests per second per client address (burst 60).

### Editing bindings

Admins edit bindings at **Settings, Access** (`#/settings/access`) or through `PUT /api/admin/access/bindings`. The page lists the providers, the bindings, the signed-in people with their resolved role and the binding that gave it, and a dry run: enter a provider, groups, teams, organizations or a verified email (and a repository) to see who would get what without signing anyone in.

`auth.bindings_file` makes edits survive a restart: the server writes it atomically with mode `0600`, and when the file exists it replaces `auth.bindings`. Without it, edits last until the process restarts. Every write is audited (`access.bindings.replace`, `access.revoke`, `access.resolve`), needs the `admin_access` action (the `admin` role), is refused with `403` without a same-origin `Origin` header, and is refused with `409` when it would remove the caller's own admin binding.

## Terminal sign-in

```text
$ mitoshi login --server https://mitoshi.acme.com
Open https://github.com/login/device and enter the code: WDJB-MJHT
signed in to https://mitoshi.acme.com as alice
```

The command runs the GitHub device flow through the team server. It is available only when GitHub is a sign-in method of that server; with an OIDC-only server it answers `404`, so the identity provider cannot be skipped. The server keeps the device code and the GitHub token; the terminal receives only a signed session value, valid until the server's session limit (12 h), and stores it in `$XDG_CONFIG_HOME/mitoshi/keyring/<server>.json` (`~/.config/...` when unset), directory `0700`, file `0600`. A file readable by others is refused when loaded. The session is sent as `Authorization: Bearer <session>`. `--server` defaults to `MITOSHI_SERVER`, must be `https` (plain `http` only on loopback), and the GitHub OAuth app needs the device flow enabled. The same bindings apply: a person with no matching binding is told so and gets no session.

## Threat notes

- The GitHub token of a person never reaches the browser or the CLI; only the signed session does.
- A session carries no group or role claim a client can edit: roles live on the server and are re-resolved.
- The device flow is rate limited per client address, polls faster than the interval answer `slow_down` without calling GitHub, handles are unguessable, single use and expire with the device code.
- `GET /api/auth/providers` is public by design and lists only id, kind, label and path.
- `email_domain` never matches an unverified email, so a GitHub profile cannot claim a company domain.
