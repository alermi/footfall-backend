COMPOSE_FILE ?= compose-dev.yaml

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

all: build copy-swig run 

build-no-cache:
	docker build . -t camera-listen --no-cache

all-no-cache: build-no-cache run

# Generic docker-compose helpers; override COMPOSE_FILE to select compose file
compose-build:
	docker-compose -f $(COMPOSE_FILE) build

compose-up: 
	docker-compose -f $(COMPOSE_FILE) up -d
	docker-compose -f $(COMPOSE_FILE) logs -f alte-listen

compose-down:
	docker-compose -f $(COMPOSE_FILE) down

# High-level shortcuts
dev: COMPOSE_FILE=compose-dev.yaml
dev: compose-build compose-up

test: COMPOSE_FILE=compose-it.yaml
test: compose-build compose-up

prod-sim: COMPOSE_FILE=compose-prod-sim.yaml
prod-sim: compose-build compose-up

test-race:
	docker-compose -f compose-it.yaml run --rm alte-listen go test -mod=vendor -race -v ./...