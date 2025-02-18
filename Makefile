build:
	docker build . -t camera-listen
run:
	docker run --env-file=docker_env_file --name camera-listen --rm camera-listen

all: build run

build-no-cache:
	docker build . -t camera-listen --no-cache

all-no-cache: build-no-cache run

# TODO: Add copy swig files from docker container command