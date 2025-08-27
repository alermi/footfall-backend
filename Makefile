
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

compose-up: 
	docker-compose -f compose.yaml up -d
	docker-compose logs -f alte-listen

compose-down:
	docker-compose -f compose.yaml down
	
compose-build:
	docker-compose -f compose.yaml build

compose-it-build:
	docker-compose -f compose-it.yaml build

compose-it-up:
	docker-compose -f compose-it.yaml up -d
	docker-compose -f compose-it.yaml logs -f alte-listen

compose-it-down:
	docker-compose -f compose-it.yaml down

compose-it: compose-it-build compose-it-up

compose-all: compose-build compose-up

it: build 

compose-it-race: compose-it-build
	docker-compose -f compose-it.yaml run --rm alte-listen go test -mod=vendor -race -v ./...