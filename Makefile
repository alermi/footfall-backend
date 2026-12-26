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
	docker build . --target base -t footfall-backend-swig
	docker rm -f footfall-backend-swig
	docker create --name footfall-backend-swig footfall-backend-swig
	docker cp footfall-backend-swig:/app/external/rssdkadapter/rssdkadapter.go ./external/rssdkadapter/
	docker cp footfall-backend-swig:/app/external/rssdkadapter/rssdkadapter_wrap.cxx ./external/rssdkadapter/
	docker cp footfall-backend-swig:/app/external/rssdkadapter/rssdkadapter_wrap.h ./external/rssdkadapter/
	docker rm footfall-backend-swig

# A target that needs one of these files fails at once with what to do, instead of with a Compose error
.env:
	$(error .env is missing: copy .env.example to .env and fill in the Clerk values)

.env.generated.infisical-client:
	$(error .env.generated.infisical-client is missing: run make setup first)

# A build that can't pull the SDK image stops with Docker's bare 401, so the targets that build the app say what to
# do about it. echo, && and || work alike in sh and in cmd, which Make uses on Windows when sh isn't on the PATH.
# Those build lines start with @, or Make would print this text before every build.
NO_SDK_HINT := (echo Could not build. If the error above names ghcr.io/alermi/rssdk, this machine cannot pull the camera SDK. && \
	echo To build without it, put CAMERA_SDK=no-rssdk in .env, as README.md explains. && exit 1)

setup: .env .env.generated.infisical-server
	docker compose -f compose-infra.yaml run --rm --build setup-infisical-client

dev: .env .env.generated.infisical-client
	@docker compose -f compose-dev.yaml build footfall-backend || $(NO_SDK_HINT)
	docker compose -f compose-dev.yaml up -d --no-build footfall-backend
	docker compose -f compose-dev.yaml logs -f footfall-backend

# --remove-orphans: prod-sim shares this Compose project. Its exited db-migrate would outlive the network this down
# removes, and the next prod-sim start would fail with "network not found".
dev-down:
	docker compose -f compose-dev.yaml down --remove-orphans

check:
	docker build --target check --progress=plain --output type=cacheonly .

test-down:
	docker compose -f compose-it.yaml down --remove-orphans

# The test targets list this before test-down: the Compose on Linux CI checks env files even on down
.env.generated.infisical-server:
	docker compose -f compose-setup.yaml run --rm --build setup-infisical-server

# gotestsum wraps `go test -json` and reprints every failure (name + output) in a
# "=== Failed" block at the very end, so CI logs don't bury it. No -v needed:
# verbosity comes from -json, and gotestsum decides what to print.
# testname = one line per test; use --format pkgname for one line per package.
GOTESTSUM := gotestsum --format testname --junitfile /app/internal/test-report.xml
TEST_BUILD := docker compose -f compose-it.yaml build footfall-backend || $(NO_SDK_HINT)

test: .env .env.generated.infisical-server test-down
	@$(TEST_BUILD)
	docker compose -f compose-it.yaml run --rm footfall-backend \
		$(GOTESTSUM) -- -short -p 1 ./...

test-race: .env .env.generated.infisical-server test-down
	@$(TEST_BUILD)
	docker compose -f compose-it.yaml run --rm footfall-backend \
		$(GOTESTSUM) -- -short -timeout=30m -p 1 -race ./...

test-long: .env .env.generated.infisical-server test-down
	@$(TEST_BUILD)
	docker compose -f compose-it.yaml run --rm footfall-backend \
		$(GOTESTSUM) -- -timeout=30m -p 1 ./...

test-race-long: .env .env.generated.infisical-server test-down
	@$(TEST_BUILD)
	docker compose -f compose-it.yaml run --rm footfall-backend \
		$(GOTESTSUM) -- -timeout=30m -p 1 -race ./...

test-coverage: .env .env.generated.infisical-server test-down
	@$(TEST_BUILD)
	docker compose -f compose-it.yaml run --rm footfall-backend sh -c \
		"$(GOTESTSUM) -- -short -p 1 -coverprofile=/app/internal/coverage.out ./... && go tool cover -html=/app/internal/coverage.out -o /app/internal/coverage.html"

# Debug tests with Delve on port 2345
# Usage: make debug-test PKG=./internal/compensator
#        make debug-down

DEBUG_COMPOSE := docker compose -f compose-it.yaml -f compose.debug.yaml

debug-test: .env .env.generated.infisical-server test-down
	@$(DEBUG_COMPOSE) build footfall-backend || $(NO_SDK_HINT)
	$(DEBUG_COMPOSE) up --build test-postgres test-infisical -d
	$(DEBUG_COMPOSE) run --rm --service-ports footfall-backend \
		dlv test --listen=:2345 --headless=true --api-version=2 --log $(PKG) -- -test.v -test.timeout=30m

debug-down:
	$(DEBUG_COMPOSE) down

# All three files in one command, so prod-sim runs in the infra's Compose project and reaches its services by name
PROD_SIM_COMPOSE := docker compose --env-file .env --env-file .env.generated.infisical-client --env-file prod-sim.env -f compose-infra.yaml -f compose-prod.yaml -f compose.prod-sim.yaml

prod-sim: prod-sim-up
	$(PROD_SIM_COMPOSE) logs -f footfall-backend

# prod-sim without following the logs, which prod-sim does until you stop it. CI starts prod-sim with this.
prod-sim-up: .env .env.generated.infisical-client
	docker compose -f compose-infra.yaml up -d --wait
	$(PROD_SIM_COMPOSE) build footfall-backend
	$(PROD_SIM_COMPOSE) up -d --no-build footfall-backend

# Not PROD_SIM_COMPOSE, which needs the generated client file. --remove-orphans is what stops the app here.
prod-sim-down:
	docker compose -f compose-infra.yaml down --remove-orphans
