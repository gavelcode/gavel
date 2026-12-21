---
title: Server architecture
type: reference
description: Current structure of the server composition root — the v1 HTTP layer, mux, and platform glue.
resource: https://github.com/gavelcode/gavel/tree/main/apps/server
tags: [architecture, server, http]
---

# Server Architecture

> This documents the current server structure. It is a working implementation,
> not necessarily the final design.

Scope: `apps/server/` — HTTP API composition root.

## Done

All domain logic, application use cases, persistence adapters, and the HTTP
layer live in `core/`. The server binary is pure wiring: it builds the DI
graph and starts the chi router. PostgreSQL is the only persistence
technology, its schema evolved by versioned goose migrations.

---

## Role

The server (`apps/server/`) is a thin composition root over `core/`. It owns:

- `cmd/gavel-server/main.go` — DI wiring, config loading, graceful shutdown.
- `internal/platform/config/` — 12-factor env var loading.
- `internal/platform/frontend/` — embedded SPA serving via Bazel runfiles.

Everything else — domain aggregates, use cases, repository implementations,
HTTP handlers, middleware, router, bootstrap seeding — lives in `core/`.

## Structure

```
apps/server/
├── cmd/gavel-server/          # Composition root (wiring only)
└── internal/
    └── platform/
        ├── config/            # Env var loading (12-factor)
        └── frontend/          # Embedded web frontend loader (Bazel runfiles)
```

The Postgres connection, dbkit wrapper, and testcontainer helper live in
`core/platform/infrastructure/database/`. Postgres adapters per BC live
under `core/<bc>/infrastructure/postgres/`. The HTTP router lives in
`apps/server/internal/api/v1/`, the SPA fallback and config in
`apps/server/internal/platform/`, and the auth middleware and HTTP helpers in
`core/platform/userinterface/api/httpx/`.

## Key decisions

- **No server-specific domain, application, infrastructure, or userinterface
  layers.** Everything is in `core/`. The server is a binary that wires the
  graph and hosts the chi listener.
- **IAM is Vernon-strict, not flat CRUD.** Tenant, User, Session, and
  APIToken are aggregates in `core/iam/domain/`. Application use cases for
  login, token issuance, etc. live in `core/iam/application/`. Postgres
  adapters in `core/iam/infrastructure/postgres/`.
- **Handlers use the Published Language.** HTTP DTOs and the RFC 7807
  problem-details mapper live in `core/platform/userinterface/api/httpx/`
  (cross-cutting) and the per-BC feature folders for resource DTOs.
- **PostgreSQL only.** `pgx/v5` via `database/sql`. Connection pool tuning
  documented in [postgres-pool-tuning.md](../design/postgres-pool-tuning.md).
- **Versioned migrations.** goose (as a library) applies numbered,
  embedded, forward-only migrations from
  `core/platform/infrastructure/database/migrations/`, recording applied
  versions in `goose_db_version` so re-runs are a no-op. `00001_bootstrap.sql`
  is the baseline schema; later changes are new numbered migrations, never
  edits to an applied one.
- **First-run tenant + admin seeding.** On first boot (no users yet),
  `gavel-server serve` seeds the `default` tenant and admin `admin@gavel.local`
  (`must_change_password=true`); `migrate` stays schema-only and never seeds.
  The password comes from `GAVEL_ADMIN_PASSWORD` or is generated and logged once
  after the seed commits; the composition root hashes it (random Argon2id salt)
  and passes the hash to `database.Seed`, which stays free of IAM and crypto
  concerns and reports whether it seeded. No fixed hash is shipped.
