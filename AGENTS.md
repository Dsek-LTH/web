# AGENTS.md

This file holds rules for how code is written, and every agent session
loads it, so keep it short. State each rule once; when you learn
something, rewrite the rule it changes instead of appending a note.
Explanations, investigations and findings go in commit messages, code
comments or `docs/`, not here.

The website of the D-guild (D-sektionen inom TLTH), www.dsek.se. The Go API
(`apps/api`) owns all data, validation and authorization; the SvelteKit app
(`apps/web`) renders pages and calls it, with no database of its own.
`docs/development.md` covers setup, mocks, tests, auth, observability and
deployment; `make` lists every command.

- Dev: `make db` (Postgres, Meilisearch, poppler; migrates and seeds), then
  `make dev` (API on 8090, web on 5173). `AUTH_MOCK=true` in
  `apps/api/.env` makes every request a member holding every policy.
- The `.env` files are tracked on purpose and hold only dev values.

## Before you're done

- `make fmt` (golangci-lint's goimports, gofumpt and golines for Go - not
  plain gofmt - and Prettier for the rest). `make lint-api` fails on
  unformatted Go.
- `make lint-api test-api` and/or `make lint-web test-web` for the half you
  touched, or `make check` for everything CI checks except e2e.
- After a query or schema change: `make generate`. After an API change:
  `make generate` (or `pnpm generate:api` in `apps/web`); CI fails if
  `schema.d.ts` is stale.
- After touching a `+page.ts` or a layout load: `pnpm build` or `make e2e`
  (see Gotchas). After routing or load changes: `make e2e`.
- One Go test: `go test ./... -run TestName` in `apps/api`. Tests needing
  Postgres skip without it, so run them with `make db` up.

## Where code goes

### Go (`apps/api`)

Requests flow `internal/api` (huma) → `internal/<domain>` (`Service`) →
sqlc's `*db.Queries` → Postgres. Each layer only calls the one below it
(`huma_me.go`, which reads the identity and a few queries for `GET /me`,
is the exception).

- `cmd/api/main.go` wires everything: config, the pool, each domain's
  `NewService`, and `api.Services` for the router. The other `cmd/`s are
  separate binaries (migrate, seed, openapi, seed-documents, and poppler,
  which runs in its own container).
- `internal/api/huma_<domain>.go` holds one domain's routes: a
  `register<Domain>Routes(api, service)` called from `registerRoutes`, its
  unexported `...Input`/`...Output` wrapper structs (path, query, `Body`),
  and handlers that translate between those and the service, nothing more.
  No SQL, policy checks or business rules here.
- `internal/<domain>` is one package per domain:
  - `service.go` - `Service`, `NewService`, the domain's sentinel errors
    (`ErrNotFound`, `ErrInvalidInput`, ...) and its operations. Methods
    take `ctx` and plain parameters or a `...Params`/`...Input` struct,
    call `auth.Require`, validate, run queries and return DTOs. Split large
    domains into more files by topic (`calendar.go`, `announcements.go`).
  - `types.go` - the exported DTOs the API sends and receives, with their
    `json`/`doc` tags and enum `Schema` methods.
  - `convert.go` - `to<Thing>` functions mapping sqlc rows to DTOs
    (resolving translations and redactions), with `internal/dbutil`'s
    pgtype helpers.
  - Multi-statement writes run in one transaction through the service's
    `pgx.BeginFunc` helper with `s.queries.WithTx(tx)`.
- Outside services (Discord, push, file storage) are interfaces in
  `internal/integrations` with mocks, injected through `NewService`.
- Small shared packages hold what several domains need: `apitypes` (shared
  DTOs and `EnumSchema`), `apinames` (policies), `dbutil`, `validate`,
  `sanitize`, `slug`, `locale`. A domain may use another domain's exported
  helpers (`comments.CanDelete`, `nollning.StabenViewFor`); never import
  `internal/api` from a domain.
- `internal/db`: `schema.sql`, `queries/<domain>.sql` and `migrations/` are
  hand-written; the rest is sqlc's output.

### Frontend (`apps/web/src`)

- `routes/(app)/<section>/` holds a section's pages and the components
  only it uses, next to them (`news/Article.svelte`,
  `news/RemoveArticleDialog.svelte`). `(nollning)` is the nollning site.
  Loads are `+page.ts`; `+page.server.ts` only when they need the server
  (see Frontend below).
- `lib/<domain>/` (`lib/news`, `lib/events`, ...) holds code several
  routes of one domain share: zod schemas, types, helpers and their tests,
  with server-only parts (form actions) in `lib/<domain>/server/`.
- `lib/components/` holds components used across sections;
  `lib/components/ui/` is shadcn-svelte (added with its CLI, built on
  bits-ui). Use those primitives before writing new ones.
- `lib/utils/` holds small generic helpers; `lib/server/` code that only
  runs on the server. `lib/api/` is the generated API client.
- Translations are paraglide messages in `src/translations/{sv,en}.json`,
  used as `m.key()` from `$paraglide/messages`.

## Go owns validation and authorization

Never reimplement either in TypeScript, even client-side only: the browser
and the native app call the API directly, so a copy is redundant or drifts.

- Services call `auth.Require(ctx, policy)` and take the acting member from
  the context, never from a request body. A caller without a session is an
  anonymous identity (roles `*`), not a 401. New policies go in
  `internal/apinames` (and `All()`, so the seed grants them in dev).
- Per-resource permissions come back on the resource (`canEdit`,
  `canDelete`, computed by the same check the write runs). Flat UI toggles
  may read `user.policies.includes(...)`.
- Pure-proxy mutations (delete, like, attend, dismiss, ...) call Go directly
  from the component - no SvelteKit action, no zod (see
  `news/RemoveArticleDialog.svelte`). Authoring forms may keep a zod schema
  and a server action as instant feedback only.
- A page someone can't use answers 401 (logged out) or 403, not an empty
  page: pass Go's status on when the load's own data is gated (`goError`),
  otherwise gate the load with `$lib/utils/access` (`requireCanEdit` with
  the resource's `canEdit`, or `requirePolicy` with the policy the page's
  action needs).
- The only other checks in SvelteKit are `/yrka` (it sends an email from
  SvelteKit) and the nollu group manage page (listing groups is public).
- Translated fields come back as the raw pair (`nameSv`/`nameEn`, for edit
  forms) plus one resolved field (`name`, from `Accept-Language`); the
  frontend never resolves a translation itself.

## Go style

Idiomatic Go, with descriptive names: full words (`member`, `row`,
`request`, `input`, `builder`, `groupID`) over `m`, `r`, `br`, `in`, `b`,
`gID`. A name's length follows how far from its declaration it's used.

- Short names only where Go readers expect them: receivers (`s *Service`),
  `ctx`, `err`, `ok`, `id`, `tx`, `q` (sqlc queries), `i`/`j`, `tc`, `wg`,
  `fn`, `w`/`r` in HTTP handlers, `t`/`b` in tests, and a loop variable used
  within a few lines.
- No made-up abbreviations (`occ`, `km`, `uid`). `varnamelen` catches short
  names, not abbreviations, so review those.
- Wrap errors with what was being done, prefixed by the package:
  `fmt.Errorf("articles: publish %s: %w", slug, err)`. Callers compare
  with `errors.Is` against the domain's sentinel errors, never by message;
  wrap caller mistakes in `ErrInvalidInput` so they answer 422.
- Pass the request's `ctx` down; `context.Background()` only in `main`
  and background jobs.
- Accept interfaces where a dependency is swapped in tests
  (`integrations`), concrete types otherwise; return structs. No
  package-level mutable state.
- Table-driven tests (a `tc` per case) where cases share a shape; use the
  standard `testing` package.
- Log with `slog` attributes
  (`slog.Error("articles: post to Discord", "slug", slug, "err", err)`), not
  formatted strings. Never log tokens, cookies or authorization headers.
- Rename identifiers with `gopls rename`; `gofmt -r` also renames
  same-named fields and selectors.

## Svelte and TypeScript style

- Svelte 5 runes only: `$props`, `$state`, `$derived`, and `$effect`
  only for syncing with something outside Svelte (derive values instead).
  Snippets instead of slots, `onclick` instead of `on:click`, `$app/state`
  instead of `$app/stores`, and no new `svelte/store` stores.
- Type props inline on the destructure
  (`let { slug, children }: { slug: string; children: Snippet } = $props()`);
  API data uses the generated schema types (see Frontend).
- No `any`: narrow `unknown`, or fix the type.
- Keep components small: when one does several things or passes many
  props down, split it, and move logic that isn't markup into a `.ts`
  module next to it (`news/likes.ts`) with a test.
- Style with Tailwind classes and the theme's colour tokens, not
  hard-coded colours; a `<style>` block only for what Tailwind can't
  express (keyframes, complex animations).
- All user-facing text goes through paraglide, in both `sv` and `en`.

## Comments

Comments say what the code does and why, for a reader who never saw the
old SvelteKit/Prisma app. Mention the old app only when it is the real
reason (data it wrote to production, URLs or ids other clients still use).
No "ported from", no PR or issue numbers, no phase or task names.

Commit messages: an imperative, sentence-case subject of at most 72
characters without a type prefix, then a short prose body, wrapped at 72,
on what changes and why, including anything a deployer must do. A merge of
`main` names the upstream PRs it brings in and how they were ported.

## API

huma (`humago` on the stdlib `ServeMux`), code-first: handlers take and
return Go structs and huma generates the OpenAPI document (`/docs`).

- Paths are plural kebab-case, nested only for sub-resources, one key per
  resource: `{slug}` (articles, events, songs), `{studentId}` (members),
  `{shortName}` (committees), `{name}` (doors), `{id}` otherwise.
- POST on a collection creates (201 + the resource), PUT replaces the whole
  resource (200 + it), DELETE removes (204). No PATCH. Other state changes
  are `POST /{resource}/{key}/{verb}`; the caller's own toggles are
  PUT/DELETE on a noun (`/articles/{slug}/like`). Lists take
  `page`/`pageSize`; hidden items `includeDeleted`/`onlyDeleted`/
  `includeUnpublished`.
- Request bodies are `<Thing>Input`; responses are domain-prefixed nouns
  (`NotificationGroup`, not `Group`, since huma names schemas after the
  bare type name and duplicates panic at startup); paged lists are
  `<Thing>List`. Never an anonymous body struct.
- Errors go through `humaServiceError` (`internal/api/huma_errors.go`): 404
  naming what wasn't found, 422 for `ErrInvalidInput`, 409 for conflicts.
- Enums are named string types with a `Schema(huma.Registry)` method
  returning `apitypes.EnumSchema(r, "Name", values...)`.
- Every operation has an OperationID, Summary, a Description naming the
  policy it needs, and exactly one tag from `apiTags`
  (`internal/api/config.go`). Every DTO field has a `doc:` tag unless it's
  in `router_test.go`'s `selfExplanatory`. `go test ./internal/api`
  enforces this.
- Unset fields are omitted (pointer + `omitempty`), never `null`; slices
  serialize as `[]`.
- Only `GET /salto/{door}`, `POST /search/sync/password` and `/auth/*` are
  plain handlers; raw bodies (ICS, CSV, files) are huma operations
  (`rawOutput`).
- **Changes are additive only**: the native app calls the API and old
  builds stay installed for months. Add optional fields and new endpoints;
  never remove, rename or tighten. Replace by adding beside and removing
  later. CI runs `oasdiff breaking` (`make api-diff`); an intended break
  needs the `api-breaking` label.

### Adding an endpoint or a domain

1. SQL in `internal/db/queries/<domain>.sql`, then `make generate`.
2. Logic in `internal/<domain>` (`Service`, sentinel errors,
   `auth.Require`); DTOs in its `types.go`, shared shapes in
   `internal/apitypes`.
3. Routes in `internal/api/huma_<domain>.go`, registered from `NewRouter`;
   the domain's sentinel errors in `huma_errors.go`; a tag in `apiTags` for
   a new domain.
4. Authorization cases in `internal/api/authz_*_test.go`: who is denied,
   who is allowed, any owner exception (`e.gate` covers "needs policy X").
5. `go test ./internal/api`, `make generate`, then use it from the frontend.

## Database

pgx + sqlc. `internal/db/schema.sql` is hand-written and what sqlc
generates from; everything else in `internal/db` except `pool.go` is
generated.

- A schema change is a migration
  (`internal/db/migrations/<timestamp>_<name>.up.sql`, timestamp after the
  newest) with a real `.down.sql`, plus the same change in `schema.sql`.
  `check-schema.sh` catches disagreements in tables, columns, types and
  nullability, not foreign keys, indexes or defaults - review those.
  `TestMigrationsRoundTrip` fails unless each down restores the schema
  exactly.
- Deploys roll: a release's migrations run while the previous release
  still serves, for the minute or so the rollout takes (the Prisma app's
  deploys did the same). Additions are safe. Dropping, renaming or
  tightening something the previous release uses is allowed, but its
  requests on that table fail until the rollout ends: say so in the
  commit message, so the deploy can happen at a quiet time.
- Queries use named `sqlc.arg('name')` params (positional params of the
  same type can silently swap) and explicit column lists, never
  `SELECT *`/`RETURNING *`.
- Some columns are camelCase (`"workerId"`, `"isDisabled"`). Unused tables
  from removed features (webshop, expenses) stay on purpose.
- The dev database is seeded fake data; production has years of real data.
  Never let an empty or sparse dev table justify simpler migration or
  backfill logic.

## Frontend

- Types and client are generated (`$lib/api/schema.d.ts`,
  `$lib/api/client.ts`, openapi-fetch). Call `api.GET("/articles/{slug}",
...)` at the call site; no hand-written DTOs or per-endpoint wrappers.
  Types are `components["schemas"][...]` (or a `Pick`) without `| null`.
- Loads are universal (`+page.ts`) by default and pass their own `fetch`
  (`api.GET(..., { fetch })`); `handleFetch` adds the session cookie during
  SSR. Use a server load or action only for cookies, `locals`, secrets or a
  real upload, and call Go there through `serverApi(event)`
  (`$lib/server/apiClient`) - the shared `api` without the event's `fetch`
  is anonymous on the server.
- Pass Go's status and `detail` on when a load fails, not a fixed 500.
- Uploads: typed bodies with `...multipart` from `$lib/api/client`.
- Pages rendering `<NotImplemented />` have real loads; only their UI is
  missing.
- New pages with parameters go in `dynamicRoutes` in
  `e2e/routes.spec.ts`; others are covered automatically. Keep e2e to
  smoke tests and a few important flows.

## Nollning

`internal/nollning` is the only code that knows the current season and
phase; every other domain asks it. Articles and events belong to a season
through `nollning_season_id` (setting it needs
`nollning:content:associate`). Season content stays out of the general
lists, the main calendar feed and Discord; lists include it with
`nollningSeasonId` or `includeNollning`. This site's forms never set a
season and keep the one an edited item has.

## Background work

Every replica runs the in-process timers and sweeps (scheduled article
announcements, ticket lotteries and offer expiry) and may start the search
sync, so whatever must happen once has to hold across replicas: claim the
row (articles' `announced_at`), lock it (`FOR UPDATE`), or take an advisory
lock (`dbutil.WithXactLock`, or `dbutil.TryLock` for long work) with a
`dbutil.LockClass` of its own. In-process mutexes, maps and caches may
speed things up, never keep replicas apart.

## Gotchas

- **`.server.ts` in universal loads**: importing a `.server.ts` file or
  anything under `$lib/server` from a `+page.ts` (even indirectly) breaks
  the client bundle. svelte-check, eslint and SSR curl don't catch it;
  `pnpm build`, a real browser load or `make e2e` does.
- **Streamed layout data**: an unawaited promise from a layout load streams
  every page under it, and a streamed page is sent with status 200 even
  when it renders an error. Await layout data (`Promise.all`).
- **Restarting the backend**: `kill $(lsof -ti tcp:8090)`; a pattern-based
  `pkill` can miss `go run`'s binary.
- **Svelte 5 bindable fallbacks**: `bind:value={undefined}` into a
  `$bindable("")` prop throws; give omitted API fields a fallback (`?? ""`).

## External contracts - don't change these

- `GET /salto/{door}` on the SvelteKit origin (proxying Go's): the
  university's Salto door system polls it. Its output must stay
  byte-identical.
- SvelteKit URLs other clients use, kept as thin proxies to Go:
  `/events/subscribe`, `/nollning/events/subscribe`, `/api/sync`,
  `/api/notifications/uploadToken`, `/api/alarm`,
  `/api/members/picture/{studentId}`, `/api/openapi.json`,
  `/medals/download-csv`, and the legacy `/events/id/{id}` redirects.
- `/auth/*` on the backend (Authentik redirect URIs) and `GET /me` (called
  by `hooks.server.ts` on every request).
