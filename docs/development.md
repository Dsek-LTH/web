# Development

How the project runs, tests and deploys. `AGENTS.md` has the rules for
changing it; `make` lists every command.

## Repository

- `apps/web/` - the SvelteKit app (Svelte 5, TypeScript, Tailwind,
  paraglide for sv/en translations in `src/translations`).
- `apps/api/` - the Go API. `cmd/api` is the server; `cmd/migrate`,
  `cmd/seed`, `cmd/seed-documents` and `cmd/openapi` are the other commands.
  `cmd/poppler` is a service of its own: it extracts the text of PDFs for
  search with poppler's `pdftotext`, in a container apart from the API
  (the Dockerfile's `poppler` target), so a C PDF parser runs without the
  API's secrets and memory.
- `tools/` - a Go module holding the repo-wide tools (golangci-lint,
  govulncheck, oasdiff, lefthook), a module of its own so their
  dependencies can't move the API's. Add one with `go get -tool` there and
  keep its `go` line equal to `apps/api`'s. The API's own tools (air, sqlc,
  migrate, seed) are `tool` dependencies in
  `apps/api/go.mod`. All run with `go tool`; nothing is installed globally.
  actionlint is pinned in the Makefile instead, since its YAML library
  clashes with oasdiff's.
- `docker-compose.yml` - local Postgres (`dsek-db`), Meilisearch and
  poppler; `podman-dev.yaml` is the same for podman.
- `lefthook.yml` - the opt-in pre-push hook (`make hooks`), running the
  linters for what a push touches.

## Running locally

Needs the Node version in `apps/web/.nvmrc`, the pnpm in
`apps/web/package.json`'s `packageManager` (`corepack enable` follows it),
the Go in `apps/api/go.mod`, and Docker.

1. `make setup` - dependencies, tools and Playwright's Chromium.
2. `make db` - Postgres (5432), Meilisearch (7700) and poppler (8800), then
   migrate and seed. The seed wipes the local database and fills it with
   deterministic fake data.
3. `make dev` - the API (8090, hot reload) and the web app (5173);
   `make dev-api` / `make dev-web` for one of them.

Settings come from `apps/web/.env` and `apps/api/.env`, tracked so a fresh
clone runs without copying anything; variables set in the environment win.
Each file has only what its half reads; the public URLs both need are in
both.

Mocks, each opt-in, logged loudly, and never on in a deployment:

- `AUTH_MOCK=true` (on by default) - every request is a fixed real member
  (`AUTH_MOCK_STUDENT_ID`, or any member) holding every policy. Logging out
  makes the browser anonymous until you log in again. Unset it to log in
  through Authentik's dev client. With `AUTH_MOCK_REQUIRE_COOKIE=true`
  too (the e2e tests), only requests carrying a `dsek_session` cookie are
  that member; the rest are anonymous.
- `STORAGE_MOCK=true` - no MinIO: uploads are dropped, listings are empty.
  Needed unless you have MinIO credentials. `make seed-documents` (`-clean`
  to remove) writes sample meeting documents to the MinIO in
  `apps/api/.env`, and refuses anything but localhost or a sandbox.
- `PUSH_MOCK` - push notifications are logged, not sent, unless it is
  exactly `false`. In-app notifications are always real.

Search needs Meilisearch (without `MEILISEARCH_HOST` it answers 503) and an
index build: `POST /search/sync` as an admin. Each index is built in a copy
that replaces it once full, so searches keep working during a build. The
governing and meeting documents need poppler; `make db` builds its image
once, so after changing `cmd/poppler` rebuild it with
`docker compose up -d --build poppler`. Its tests need `pdftotext`
(poppler-utils) installed and skip without it.

## Auth

Go is the OIDC client (Authentik, PKCE) and the session authority:
`/auth/login`, `/auth/callback`, `POST /auth/logout`. The session is an
encrypted cookie (no server-side store), scoped by `AUTH_COOKIE_DOMAIN`
so both origins get it, and `Secure` when `PUBLIC_FRONTEND_URL` is https
(`AUTH_COOKIE_SECURE` overrides it). It is called `dsek_session` unless
`AUTH_COOKIE_NAME` (read by both the API and SvelteKit) says otherwise:
production's cookie is scoped to `dsek.se`, so staging
(`dsek_session_staging`) and each PR preview (`dsek_session_pr_<n>`), which
browsers also send it to, use names of their own. Expired
sessions refresh transparently. Members are only created in
`/auth/callback`.

`auth.Middleware` resolves every request to an `auth.Identity` (member,
roles, policies). Policies are strings (`internal/apinames`) granted to
roles or student ids in `api_access_policies`. `hooks.server.ts` calls
`GET /me` with the caller's cookies and sets `locals.user` and
`locals.member`.

## Tests

- `go test ./...` in `apps/api`. Tests needing Postgres skip without it:
  the authorization tests (`internal/api/authz_*_test.go`) and the
  migration round trip (`cmd/migrate`) create, migrate and seed a throwaway
  database next to `POSTGRES_URL`'s and drop it afterwards;
  `internal/articles` uses the dev database inside a rolled-back
  transaction.
- `pnpm test` (vitest) in `apps/web`.
- `make e2e` - Playwright, in `apps/web/e2e` (needs the Postgres
  container). It starts its own servers: a backend on `127.0.0.1:8091`
  (`e2e/api.sh`) on a `dsek_e2e` database it drops, migrates and seeds every
  run, with auth and storage mocked, and a production build of the frontend
  on `localhost:4173`. The dev database and servers are left alone. The two
  servers are on different hosts as in a deployment and auth is mocked only
  for requests with a session cookie, so a server-side call to Go that
  drops the caller's cookies fails the test (local dev, where every request
  is the mock member, never shows it). `routes.spec.ts` opens every page and
  fails on an error status, an uncaught exception or a console error;
  `publish.spec.ts` writes an article and an event and creates and edits a
  nollning season through their forms.
  One test: `pnpm test:integration -g "publish an event"`.

## Migrations

The first migration, `20261103200000_baseline`, is the schema the old
Prisma app's migrations had built (no down file). `migrate up` builds a
database from nothing, and adopts a Prisma-migrated database by recording
the baseline as applied, only if its `_prisma_migrations` lists exactly the
migrations the baseline replaced (`cmd/migrate/adopt.go`).
`TestMigrationsRoundTrip` runs every down migration and fails unless it
restores exactly the schema before its up (columns, constraints, indexes,
enums, sequences, views, functions, triggers; not column order or data).
`go tool migrate up` / `down [n]` / `version` / `force <version>` in
`apps/api`.

## Logging, tracing and metrics

The backend logs with `log/slog` to stderr: text by default, JSON with
`LOG_FORMAT=json`, level from `LOG_LEVEL`. Every request gets one line with
method, route pattern, status, duration and member.

Tracing (OpenTelemetry, `internal/tracing`) is off unless
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` (or `OTEL_EXPORTER_OTLP_ENDPOINT`) is
set; `OTEL_SERVICE_NAME` defaults to `dsek-api`. Spans cover every request,
query and outgoing HTTP call, and continue the SvelteKit server's trace.
Locally: `docker compose --profile tracing up -d` starts Jaeger
(http://localhost:16686); uncomment the endpoint in `apps/api/.env`.

Prometheus metrics are on `GET /metrics` of both halves, for a scraper
sending `Authorization: Bearer $METRICS_TOKEN`; without the variable,
`/metrics` answers 404.

## CI and deployment

`.github/workflows`: `node.js.yml` (frontend), `go.yml` (backend), `e2e.yml`
(Playwright), `api-breaking.yml` (`oasdiff breaking` against the base
branch; `make api-diff` runs it locally), `repo.yml` (`make lint-root` and
`make lint-ci` on the files outside the apps), and the deploys. The checks
`build`, `backend`, `playwright`, `oasdiff` and `lint` can be required to
merge: their workflows run on every pull request and skip the job, which
counts as passing, when nothing it covers changed. Don't give them
`on: paths`, or a pull request that doesn't touch those paths can never be
merged. `images.yml`
builds the `web`, `api` and `poppler` images into
`registry.dsek.se/<namespace>/`, OKD's own registry, which the ImageStreams
of the same names in the Kubernetes manifests (the dumbo-m repository)
deploy from. `deploy.yml` pushes to `web` on a published release, also
tagging each image with the release; `deploy-staging.yml` pushes to
`web-staging` on every push to `main`; `deploy-pr.yml` builds the images of
every pull request and, with the `preview` label, pushes them to
`web-pr-<number>`.

To roll production back, point an image's `latest` at an earlier release:
`oc tag web/api:<release> web/api:latest` (and the same for `web` and
`poppler`).

Deployments run `/app/migrate up` before the server (`/app/api`) starts.
The api image also contains `/app/seed`, which wipes the database and is
only for PR previews.
