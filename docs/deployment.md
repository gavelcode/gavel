---
title: Server deployment
type: how-to
description: Building, configuring, and running gavel-server — database bootstrap and environment variables.
tags: [deployment, server, operations]
---

# Server Deployment

`gavel-server` is a single static Go binary that serves the API, web
dashboard, and manages centralized baselines for teams.

## Build

```bash
bazel build //apps/server/cmd/gavel-server
# Binary at bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server
```

## Database

PostgreSQL is the only supported database. Versioned goose migrations apply
automatically on startup — no manual migration step required.

```bash
createdb gavel
```

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `GAVEL_ADDR` | `:8080` | HTTP listen address |
| `GAVEL_DATABASE_URL` | `postgres://localhost:5432/gavel?sslmode=disable` | PostgreSQL connection string |
| `GAVEL_ADMIN_PASSWORD` | *(generated)* | Initial admin password, used only on first boot. If unset, a strong random one is generated and logged once. |
| `GAVEL_SESSION_TTL_HOURS` | `168` (7 days) | Session expiration, a whole number of at least 1 |
| `GAVEL_SECURE_COOKIES` | `false` | Set to `true` in production (requires HTTPS) |
| `GAVEL_DATA_DIR` | `./data` | Data directory for file storage |

A setting that cannot be read stops the server at start, with a message that
names the variable and the value; nothing falls back to a default silently.

## Start

```bash
gavel-server serve
```

Or apply migrations only (without starting the server):

```bash
gavel-server migrate
```

`migrate` applies the schema and nothing else — it does **not** seed the tenant
or admin. First-boot seeding happens only under `serve`, so a `migrate`-only
init job leaves an empty `iam_users`; you must run `serve` at least once to get
the admin credential. Both are idempotent and safe to re-run.

## First boot

On a fresh database, `gavel-server serve` applies the versioned migrations under
`migrations/` (starting with `00001_bootstrap.sql`) and then, only when the `default` tenant has no
user yet, seeds:

1. The `default` tenant
2. An admin user `admin@gavel.local` with `must_change_password=true`

The admin's password comes from `GAVEL_ADMIN_PASSWORD`. If you don't set it,
`gavel-server` generates a strong random one and logs it **once** at startup
(`admin_password=…`) — copy it, log in, and change it. No known credential is
ever shipped, and the password is hashed with a per-install random Argon2id salt
before it reaches the database. Seeding only fires when that tenant has no user, so as long as any user
remains it does not run again — a deliberately removed or renamed admin is not
resurrected while other users exist. The one exception is an `admin@gavel.local`
that is an administrator and has no password because the first boot stopped
halfway: the next `serve` gives it one, with the same rules as above.

## Resetting a password

An operator who has the database settings can replace anyone's password
without the old one:

```bash
gavel-server user set-password --tenant acme --email owner@acme.test
gavel-server user set-password --tenant acme --email owner@acme.test --password '<temporary>'
```

Without `--password` a temporary one is generated and logged once. The person
must change it at the next login, and the sessions they had open end. API
tokens stay valid when a password changes: the command lists the ones that
still work, and `--revoke-tokens` revokes them.

## People and roles

An administrator manages the people of the organization from the Users page
or the API: list, change a role, deactivate, activate, give a temporary
password and revoke tokens. What each role may do is
`Role.Permissions` in `core/organization/domain/valueobjects/user/role.go`;
the routes and their refusals are in `openapi/v1/organization/organization.yaml`
and `openapi/v1/authentication/authentication.yaml`. `GET /me` says what the
role of the caller may do.

The organization always keeps an administrator: the last one can be neither
demoted nor deactivated. Activating somebody again does not give back the
sessions they had, but their tokens work again: revoke them if they are leaving.

## Health checks

| Endpoint | Purpose |
|----------|---------|
| `GET /healthz` | Kubernetes liveness probe (root level) |
| `GET /api/v1/health` | Application health (in the API spec) |

## Authentication

- **Web sessions**: Argon2id password hashing, opaque session tokens in
  HttpOnly + SameSite=Lax cookies
- **API tokens**: `gav_` prefixed, SHA-256 hashed in DB, shown once at
  creation. Use for CLI `--token` and CI integration

## Graceful shutdown

The server handles SIGTERM and SIGINT:

1. Stops accepting new connections
2. Drains in-flight requests
3. Closes resources in reverse order (server → database → logger/tracer)

## Frontend

The web dashboard is embedded in the server binary via Bazel runfiles.
It serves as a SPA with `index.html` fallback at the root path `/`.
The API is mounted under `/api/v1`.

## Production checklist

- [ ] Set `GAVEL_SECURE_COOKIES=true` (requires HTTPS)
- [ ] Use a strong `GAVEL_DATABASE_URL` with TLS (`sslmode=require`)
- [ ] Save the initial admin password from first boot
- [ ] Create API tokens for CI pipelines (`POST /api/v1/me/tokens`)
- [ ] Configure health check probes on `/healthz`
