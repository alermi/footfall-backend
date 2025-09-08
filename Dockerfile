# syntax=docker/dockerfile:1.6
# FROM ubuntu:20.04
# FROM golang:bullseye
FROM golang:1.24.0-bookworm AS base

# RUN  apk add build-base

RUN apt-get update
# TODO: Get rid of unnecessary packages
RUN apt-get install -y build-essential libjsoncpp-dev checkinstall zlib1g-dev make gcc wget git g++ swig openssl libcurl4-openssl-dev build-essential libpthread-stubs0-dev libc6

## Provide OpenSSL 1.1 runtime for vendor SDK libs (bookworm defaults to OpenSSL 3)
RUN echo "deb http://deb.debian.org/debian bullseye main" > /etc/apt/sources.list.d/bullseye.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends libssl1.1 \
    && rm -f /etc/apt/sources.list.d/bullseye.list \
    && apt-get update

WORKDIR /go
# ENV GO_VERSION=1.23.5
# RUN wget -P /tmp "https://dl.google.com/go/go${GO_VERSION}.linux-amd64.tar.gz"
# RUN tar -C /usr/local -xzf "/tmp/go${GO_VERSION}.linux-amd64.tar.gz"
# RUN rm "/tmp/go${GO_VERSION}.linux-amd64.tar.gz"
# ENV GOPATH=/go
# ENV PATH=$GOPATH/bin:/usr/local/go/bin:$PATH
# RUN mkdir -p "$GOPATH/src" "$GOPATH/bin" && chmod -R 777 "$GOPATH"


# Copy the source code. Note the slash at the end, as explained in
# https://docs.docker.com/reference/dockerfile/#copy
WORKDIR /app

# Copy only the SDK first to maximize cache for SWIG step
COPY external/rssdkadapter/ external/rssdkadapter/

# RUN ln -s /app/cmd/camera_listen/libjson-c.so.5.1.0 /app/cmd/camera_listen/libjsonc.so
RUN ln -s /app/external/rssdkadapter/bin/libjson-c.so.5.1.0 /app/external/rssdkadapter/bin/libjson-c.so.5

# Compile the jsoncpp.cpp file
# RUN g++ -std=c++11 -fPIC -shared -o /app/cmd/camera_listen/libjsoncpp.so /app/cmd/camera_listen/jsonwrapper/jsoncpp.cpp
# RUN g++ -std=c++11 -fPIC -shared -o /app/cmd/camera_listen/rssdkwrapper/libjsoncpp.so /app/cmd/camera_listen/jsonwrapper/jsoncpp.cpp

RUN swig -go -cgo -c++ -intgosize 64 -module rssdkadapter /app/external/rssdkadapter/rssdkadapter.i
ENV LD_LIBRARY_PATH=/app/external/rssdkadapter/bin

# Debugging
# RUN go install github.com/go-delve/delve/cmd/dlv@latest
# RUN CGO_ENABLED=1 GOOS=linux go build -gcflags "all=-N -l" -o /camera_listen ./cmd/camera_listen
# CMD ["dlv", "--listen=:4040", "--continue", "--accept-multiclient", "--headless=true", "--api-version=2", "--log", "exec", "/camera_listen" ]

ENV CGO_ENABLED=1
ENV GOOS=linux

# ----------------------------
# Dev target (Air + vendored modules)
# ----------------------------
FROM base AS dev
WORKDIR /app
COPY go.mod go.sum ./
# Existence of vendor folder makes go build use vendor modules
COPY vendor/ vendor/
COPY .air.toml .air.toml
# Install Air outside vendor mode so it can resolve its own module
#TODO: Change this to latest after we upgrade the go version to latest
RUN go install github.com/air-verse/air@v1.62.0

# Build db clear tool for dev target only
COPY internal/ internal/
COPY cmd/ cmd/
RUN go build -o ./clear ./cmd/db/clear
RUN go build -o ./seed ./cmd/db/seed
RUN go build -o ./initialize ./cmd/db/initialize
RUN go build -o ./migratebaseschema ./cmd/db/migratebaseschema

# ----------------------------
# Build using vendor modules
# ----------------------------
FROM base AS with-vendor
WORKDIR /app
COPY go.mod go.sum ./
# Existence of vendor folder makes go build use vendor modules
COPY vendor/ vendor/
COPY internal/ internal/
COPY cmd/ cmd/
RUN go build -o ./camera_listen ./cmd/camera_listen
RUN go build -o ./migratealltenants ./cmd/db/migratealltenants
RUN go build -o ./seed ./cmd/db/seed

# --------------------------------
# Build using downloaded modules
# --------------------------------
FROM base AS without-vendor
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY cmd/ cmd/
RUN go build -o ./camera_listen ./cmd/camera_listen
RUN go build -o ./migratealltenants ./cmd/db/migratealltenants

# TODO: Remove seed and auto migrate
# TODO: Move these steps to another dockerfile

# RUN go build -o ./migrate ./cmd/db/migrate
# CMD ["./migrate"]

# RUN go build -o ./seed ./cmd/db/seed
# CMD ["./seed"]

FROM without-vendor AS init-base-schema
RUN go build -o ./initialize ./cmd/db/initialize
RUN go build -o ./migratebaseschema ./cmd/db/migratebaseschema

# FROM without-vendor AS app
# CMD ["./camera_listen"]

