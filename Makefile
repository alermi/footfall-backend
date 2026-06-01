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
	init-db \
	prod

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

compose-up: 
	docker compose -f $(COMPOSE_FILE) up -d $(SERVICE)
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

test: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen go test -short -v -p 1 ./...

test-race: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen go test -short -timeout=30m -v -p 1 -race ./...

test-long: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen go test -timeout=30m -v -p 1 ./...

test-race-long: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen go test -timeout=30m -v -p 1 -race ./...

test-coverage: test-down
	docker compose -f compose-it.yaml run --build --rm alte-listen sh -c \
		"go test -short -p 1 -coverprofile=/app/internal/coverage.out ./... && go tool cover -html=/app/internal/coverage.out -o /app/internal/coverage.html"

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

prod-sim:
	$(MAKE) COMPOSE_FILE=compose-prod-sim.yaml SERVICE=alte-listen compose-build compose-up

init-db:
	$(MAKE) COMPOSE_FILE=compose-prod.yaml SERVICE=db-init compose-build compose-up

migrate-db:
	$(MAKE) COMPOSE_FILE=compose-prod.yaml SERVICE=db-migrate compose-build compose-up

prod:
	$(MAKE) COMPOSE_FILE=compose-prod.yaml SERVICE=alte-listen compose-build compose-up