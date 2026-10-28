.PHONY: \
	copy-swig \
	check \
	setup \
	dev \
	dev-down \
	test-long \
	test \
	test-race \
	test-race-long \
	test-coverage \
	test-down \
	debug-test \
	debug-down \
	prod-sim \
	prod-sim-up \
	prod-sim-down

copy-swig:
	docker build . --target base -t go-listen-swig
	docker rm -f go-listen-swig
	docker create --name go-listen-swig go-listen-swig
	docker cp go-listen-swig:/app/external/rssdkadapter/rssdkadapter.go ./external/rssdkadapter/
	docker cp go-listen-swig:/app/external/rssdkadapter/rssdkadapter_wrap.cxx ./external/rssdkadapter/
	docker cp go-listen-swig:/app/external/rssdkadapter/rssdkadapter_wrap.h ./external/rssdkadapter/
	docker rm go-listen-swig

# A target that needs one of these files fails at once with what to do, instead of with a Compose error
.env:
	$(error .env is missing: copy .env.example to .env and fill in the Clerk values)

.env.generated.infisical-client:
	$(error .env.generated.infisical-client is missing: run make setup first)

setup: .env .env.generated.infisical-server
	docker compose -f compose-infra.yaml run --rm --build alte-setup-infisical-client

dev: .env .env.generated.infisical-client
	docker compose -f compose-dev.yaml build alte-listen
	docker compose -f compose-dev.yaml up -d --no-build alte-listen
	docker compose -f compose-dev.yaml logs -f alte-listen

dev-down:
	docker compose -f compose-dev.yaml down

check:
	docker build --target check --progress=plain --output type=cacheonly .

test-down:
	docker compose -f compose-it.yaml down --remove-orphans

# The test targets list this before test-down: the Compose on Linux CI checks env files even on down
.env.generated.infisical-server:
	docker compose -f compose-setup.yaml run --rm --build alte-setup-infisical-server

# gotestsum wraps `go test -json` and reprints every failure (name + output) in a
# "=== Failed" block at the very end, so CI logs don't bury it. No -v needed:
# verbosity comes from -json, and gotestsum decides what to print.
# testname = one line per test; use --format pkgname for one line per package.
GOTESTSUM := gotestsum --format testname --junitfile /app/internal/test-report.xml

test: .env .env.generated.infisical-server test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -short -p 1 ./...

test-race: .env .env.generated.infisical-server test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -short -timeout=30m -p 1 -race ./...

test-long: .env .env.generated.infisical-server test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -timeout=30m -p 1 ./...

test-race-long: .env .env.generated.infisical-server test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -timeout=30m -p 1 -race ./...

test-coverage: .env .env.generated.infisical-server test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen sh -c \
		"$(GOTESTSUM) -- -short -p 1 -coverprofile=/app/internal/coverage.out ./... && go tool cover -html=/app/internal/coverage.out -o /app/internal/coverage.html"

# Debug tests with Delve on port 2345
# Usage: make debug-test PKG=./internal/compensator
#        make debug-down

DEBUG_COMPOSE := docker compose -f compose-it.yaml -f compose.debug.yaml

debug-test: .env .env.generated.infisical-server test-down
	$(DEBUG_COMPOSE) up --build alte-test-postgres alte-test-infisical -d
	$(DEBUG_COMPOSE) run --build --rm --service-ports alte-listen \
		dlv test --listen=:2345 --headless=true --api-version=2 --log $(PKG) -- -test.v -test.timeout=30m

debug-down:
	$(DEBUG_COMPOSE) down

# compose.prod-sim.yaml joins the infra's network, which Compose names <project>_default. The project is
# COMPOSE_PROJECT_NAME from your environment if set, otherwise the folder name. Compose lowercases a folder name and
# drops other characters, so the folder only matches when it's named in lowercase letters, digits, - and _.
export INFRA_NETWORK := $(or $(COMPOSE_PROJECT_NAME),$(notdir $(CURDIR)))_default

PROD_SIM_COMPOSE := docker compose -p go-listen-prod-sim --env-file .env --env-file .env.generated.infisical-client --env-file prod-sim.env -f compose-prod.yaml -f compose.prod-sim.yaml

prod-sim: prod-sim-up
	$(PROD_SIM_COMPOSE) logs -f alte-listen

# prod-sim without following the logs, which prod-sim does until you stop it. CI starts prod-sim with this.
# The network check comes before the slow build, so a folder name that doesn't match fails at once.
prod-sim-up: .env .env.generated.infisical-client
	docker compose -f compose-infra.yaml up -d --wait
	docker network inspect --format "prod-sim joins {{.Name}}" $(INFRA_NETWORK)
	$(PROD_SIM_COMPOSE) build alte-listen
	$(PROD_SIM_COMPOSE) up -d --no-build alte-listen

prod-sim-down:
	$(PROD_SIM_COMPOSE) down
	docker compose -f compose-infra.yaml down --remove-orphans
