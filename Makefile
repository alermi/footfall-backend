
copy-swig:
	$(eval id := $(shell docker create --env-file=.env --rm camera-listen))
	docker cp $(id):/app/internal/rssdkadapter/rssdkadapter.go ./internal/rssdkadapter/
	docker cp $(id):/app/internal/rssdkadapter/rssdkadapter_wrap.cxx ./internal/rssdkadapter/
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
	docker-compose -f compose.yaml up

compose-down:
	docker-compose -f compose.yaml down
	
compose-build:
	docker-compose -f compose.yaml build

compose-all: compose-build compose-up