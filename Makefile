build:
	docker build . -t camera-listen
run:
	docker run --env-file=docker_env_file --name camera-listen --rm camera-listen

all: build run