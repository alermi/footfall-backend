COMPOSE_FILE ?= compose-dev.yaml
SERVICE ?=

.PHONY: \
	copy-swig \
	build \
	run \
	all \
	build-no-cache \
	all-no-cache \
	compose-build \
	compose-up \
	compose-run \
	compose-down \
	dev \
	test-long \
	test \
	test-race \
	test-race-long \
	test-coverage \
	test-down \
	debug-test \
	debug-down \
	prod-sim \
	prod-sim-down \
	migrate-db

copy-swig:
	$(eval id := $(shell docker create --env-file=.env --rm camera-listen))
	docker cp $(id):/app/external/rssdkadapter/rssdkadapter.go ./external/rssdkadapter/
	docker cp $(id):/app/external/rssdkadapter/rssdkadapter_wrap.cxx ./external/rssdkadapter/
	docker cp $(id):/app/external/rssdkadapter/rssdkadapter_wrap.h ./external/rssdkadapter/
	docker rm -v $(id)

build:
	docker build . -t camera-listen
run:
	docker run --env-file=.env --name camera-listen --rm --network host  camera-listen 

all: build copy-swig

build-no-cache:
	docker build . -t camera-listen --no-cache

all-no-cache: build-no-cache run

# Generic docker-compose helpers; override COMPOSE_FILE to select compose file
# Load .env file into shell environment for variable substitution
include .env
export

compose-build:
	docker compose -f $(COMPOSE_FILE) build $(SERVICE)

# --no-build: every caller runs compose-build first, and pull_policy: build in compose-prod.yaml
# would otherwise rebuild what was just built.
compose-up: 
	docker compose -f $(COMPOSE_FILE) up -d --no-build $(SERVICE)
	docker compose -f $(COMPOSE_FILE) logs -f $(SERVICE)

compose-run:
	docker compose -f $(COMPOSE_FILE) run --rm $(SERVICE) $(CMD)

compose-down:
	docker compose -f $(COMPOSE_FILE) down

# High-level shortcuts
dev:
	$(MAKE) COMPOSE_FILE=compose-dev.yaml SERVICE=alte-listen compose-build compose-up

test-down:
	docker compose -f compose-it.yaml down --remove-orphans

# gotestsum wraps `go test -json` and reprints every failure (name + output) in a
# "=== Failed" block at the very end, so CI logs don't bury it. No -v needed:
# verbosity comes from -json, and gotestsum decides what to print.
# testname = one line per test; use --format pkgname for one line per package.
GOTESTSUM := gotestsum --format testname --junitfile /app/internal/test-report.xml

test: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -short -p 1 ./...

test-race: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -short -timeout=30m -p 1 -race ./...

test-long: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -timeout=30m -p 1 ./...

test-race-long: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen \
		$(GOTESTSUM) -- -timeout=30m -p 1 -race ./...

test-coverage: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen sh -c \
		"$(GOTESTSUM) -- -short -p 1 -coverprofile=/app/internal/coverage.out ./... && go tool cover -html=/app/internal/coverage.out -o /app/internal/coverage.html"

# Debug tests with Delve on port 2345
# Usage: make debug-test PKG=./internal/compensator
#        make debug-down

DEBUG_COMPOSE := docker compose -f compose-it.yaml -f compose.debug.yaml

debug-test: test-down
	$(DEBUG_COMPOSE) up --build alte-test-postgres alte-test-infisical -d
	$(DEBUG_COMPOSE) run --build --rm --service-ports alte-listen \
		dlv test --listen=:2345 --headless=true --api-version=2 --log $(PKG) -- -test.v -test.timeout=30m

debug-down:
	$(DEBUG_COMPOSE) down

PROD_SIM_COMPOSE := docker compose -p go-listen-prod-sim --env-file .env --env-file prod-sim.env -f compose-prod.yaml

prod-sim:
	docker compose -f compose-infra.yaml up -d --wait
	$(PROD_SIM_COMPOSE) build alte-listen
	$(PROD_SIM_COMPOSE) up -d --no-build alte-listen
	$(PROD_SIM_COMPOSE) logs -f alte-listen

prod-sim-down:
	$(PROD_SIM_COMPOSE) down
	docker compose -f compose-infra.yaml down --remove-orphans

# Uses compose-run, not compose-up: "up -d" returns 0 once the container starts, so a failed
# migration would report success. "run --rm" propagates the container's exit code.
migrate-db:
	$(MAKE) COMPOSE_FILE=compose-prod.yaml SERVICE=db-migrate compose-build compose-run
