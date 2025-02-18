
copy-swig:
	$(eval id := $(shell docker create --env-file=docker_env_file --rm camera-listen))
	docker cp $(id):/app/internal/rssdkadapter/rssdkadapter.go ./internal/rssdkadapter/
	docker cp $(id):/app/internal/rssdkadapter/rssdkadapter_wrap.cxx ./internal/rssdkadapter/
	docker rm -v $(id)

build:
	docker build . -t camera-listen
run:
	docker run --env-file=docker_env_file --name camera-listen --rm camera-listen

all: build copy-swig run 

build-no-cache:
	docker build . -t camera-listen --no-cache

all-no-cache: build-no-cache run

