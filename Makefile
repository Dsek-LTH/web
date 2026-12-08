# Repo-wide commands, run from the root: the API's through `go tool`
# (its tools are `tool` dependencies in apps/api/go.mod), the web app's
# through pnpm. `make` alone lists the targets.

API := apps/api
WEB := apps/web
POPPLER := apps/poppler-server

# Tools for the whole repo are `tool` dependencies in tools/go.mod, a
# module of their own so their dependencies can't move the API's. From
# apps/api they run with -modfile; elsewhere from tools/ (go tool needs a
# go.mod where it runs). actionlint isn't in there: it needs an older
# version of a YAML library than oasdiff does, so it's pinned here.
TOOL := go tool -modfile=$(CURDIR)/tools/go.mod
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

# Prettier for the files outside the web app (which formats itself), at
# the version apps/web locks, without a package.json in the root.
PRETTIER := pnpm --silent dlx prettier@3.9.10
ROOT_FILES := README.md AGENTS.md docs .github docker-compose.yml podman-dev.yaml \
	lefthook.yml $(POPPLER)/*.js $(POPPLER)/*.md $(POPPLER)/package.json

# What make api-diff compares against.
BASE ?= main

# Recipes don't echo their commands: each step prints a header naming the
# target and the tool instead. V=1 shows the commands too.
ifndef V
.SILENT:
MAKEFLAGS += -s
endif
MAKEFLAGS += --no-print-directory

# Headers are bold cyan on a terminal and in GitHub Actions (which renders
# colour), plain otherwise or with NO_COLOR set.
ifeq ($(NO_COLOR)$(shell [ -t 2 ] || [ -n "$$GITHUB_ACTIONS" ] || echo plain),)
BOLD := \033[1;36m
RESET := \033[0m
endif
header = printf '$(BOLD)▸ %-10s$(RESET) %s\n' '$@' '$(1)'
step = @$(header)

.DEFAULT_GOAL := help
.PHONY: help setup db migrate seed seed-documents seed-documents-clean db-shell db-reset hooks dev dev-api \
	dev-web generate fmt check lint lint-api lint-web lint-ci lint-root test \
	test-api test-web api-types e2e api-diff audit

help: ## List the targets
	@awk 'BEGIN { FS = ":.*## " } \
		/^##@/ { printf "\n%s\n", substr($$0, 5) } \
		/^[a-z-]+:.*## / { printf "  \033[36m%-11s\033[0m %s\n", $$1, $$2 }' \
		$(MAKEFILE_LIST)

##@ Setup

setup: ## Install dependencies, Go modules and Playwright's Chromium
	$(call step,web app: pnpm install)
	cd $(WEB) && pnpm install
	$(call step,poppler-server: pnpm install)
	cd $(POPPLER) && pnpm install
	$(call step,api: go mod download)
	cd $(API) && go mod download
	$(call step,tools: go mod download)
	cd tools && go mod download
	$(call step,Playwright Chromium)
	cd $(WEB) && pnpm exec playwright install chromium

db: ## Start Postgres, Meilisearch and poppler, then migrate and seed (wipes the dev data)
	$(call step,docker compose up)
	docker compose up -d
	$(call step,waiting for Postgres)
	until docker exec dsek-db pg_isready --quiet; do sleep 0.5; done
	$(MAKE) migrate seed

migrate: ## Apply the database migrations
	$(call step,migrate up)
	cd $(API) && go tool migrate up

seed: ## Wipe the dev database and fill it with fake data
	$(call step,seed)
	cd $(API) && go tool seed

seed-documents: ## Write sample meeting documents to the MinIO in apps/api/.env (local or sandbox)
	cd $(API) && go run ./cmd/seed-documents

seed-documents-clean: ## Remove the sample meeting documents again
	cd $(API) && go run ./cmd/seed-documents -clean

db-shell: ## psql on the dev database
	docker exec -it dsek-db psql -U postgres dsek

db-reset: ## Drop and recreate the dev database, then migrate and seed
	$(call step,drop and recreate the database)
	docker exec dsek-db psql -U postgres -v ON_ERROR_STOP=1 \
		-c "DROP DATABASE IF EXISTS dsek WITH (FORCE)" -c "CREATE DATABASE dsek"
	$(MAKE) migrate seed

hooks: ## Install the pre-push hook (lefthook.yml)
	cd tools && go tool lefthook install

##@ Develop

dev: ## Run the API (:8090, hot reload) and the web app (:5173) together
	$(MAKE) -j2 dev-api dev-web

dev-api: ## Run the API with hot reload
	cd $(API) && go tool air --build.cmd "go build -o ./tmp/main ./cmd/api" --build.bin ./tmp/main

dev-web: ## Run the web app's dev server
	cd $(WEB) && pnpm --silent dev

generate: ## sqlc, then the web app's API types: after a query or API change
	$(call step,sqlc generate)
	cd $(API) && go tool sqlc generate
	$(call step,API types)
	cd $(WEB) && pnpm --silent generate:api

fmt: ## Format both apps and the files outside them
	$(call step,goimports + golines)
	cd $(API) && go tool goimports -w . && go tool golines --base-formatter "go tool gofumpt" -w .
	$(call step,Prettier on the web app)
	cd $(WEB) && pnpm --silent format:fix
	$(call step,Prettier on the root files)
	$(PRETTIER) --write $(ROOT_FILES)

##@ Check

check: lint test api-types ## Everything CI checks except the end-to-end tests

lint: lint-api lint-web lint-ci lint-root ## All the linters

lint-api: ## go vet, golangci-lint, sqlc's generated code being current, schema.sql matching the migrations
	$(call step,go vet)
	cd $(API) && go vet ./...
	$(call step,golangci-lint)
	cd $(API) && $(TOOL) golangci-lint run ./...
	$(call step,sqlc diff)
	cd $(API) && go tool sqlc diff
	$(call step,check-schema.sh)
	cd $(API) && ./internal/db/check-schema.sh

lint-web: ## eslint, Prettier, svelte-check and the translations
	$(call step,eslint)
	cd $(WEB) && pnpm --silent lint --max-warnings 0
	$(call step,Prettier)
	cd $(WEB) && pnpm --silent format
	$(call step,svelte-check)
	cd $(WEB) && pnpm --silent check --fail-on-warnings
	$(call step,translations)
	cd $(WEB) && pnpm --silent check-translations

lint-ci: ## actionlint on the GitHub workflows
	$(call step,actionlint)
	$(ACTIONLINT)

lint-root: ## Prettier on the docs, workflows, compose files and poppler-server
	$(call step,Prettier)
	$(PRETTIER) --check $(ROOT_FILES)

test: test-api test-web ## The Go and vitest tests

test-api: ## The Go tests (the ones needing Postgres skip without it)
	$(call step,go test)
	cd $(API) && go test ./...

test-web: ## The vitest tests
	$(call step,vitest)
	cd $(WEB) && pnpm --silent test:unit

api-types: ## Fail if the web app's API types are stale
	$(call step,generate:api and diff)
	cd $(WEB) && pnpm --silent generate:api && git diff --exit-code src/lib/api/schema.d.ts

e2e: ## The Playwright tests (see docs/development.md)
	$(call step,Playwright)
	cd $(WEB) && pnpm --silent test:integration

api-diff: ## Breaking API changes against BASE (default main), as CI checks
	$(call step,oasdiff breaking against $(BASE))
	tmp=$$(mktemp -d) && trap 'rm -rf "$$tmp"' EXIT \
		&& git archive $(BASE) $(API) | tar -x -C "$$tmp" \
		&& if [ ! -d "$$tmp/$(API)/cmd/openapi" ]; then \
			echo "$(BASE) has no $(API)/cmd/openapi to compare with"; exit 1; fi \
		&& (cd "$$tmp/$(API)" && go run ./cmd/openapi -3.0) > "$$tmp/base.json" \
		&& (cd $(API) && go run ./cmd/openapi -3.0) > "$$tmp/head.json" \
		&& cd tools && go tool oasdiff breaking "$$tmp/base.json" "$$tmp/head.json" --fail-on ERR

audit: ## Known vulnerabilities: govulncheck, and pnpm audit for both Node apps
	status=0; \
		$(call header,govulncheck); (cd $(API) && $(TOOL) govulncheck ./...) || status=1; \
		$(call header,web app: pnpm audit); (cd $(WEB) && pnpm audit) || status=1; \
		$(call header,poppler-server: pnpm audit); (cd $(POPPLER) && pnpm audit) || status=1; \
		exit $$status
