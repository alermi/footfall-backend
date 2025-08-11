# syntax=docker/dockerfile:1.6
# FROM ubuntu:20.04
# FROM golang:bullseye
FROM golang:1.24.0-bookworm
# RUN  apk add build-base

ARG DEBIAN_FRONTEND=noninteractive
RUN --mount=type=cache,target=/var/cache/apt \
    apt-get update && \
    # TODO: Get rid of unnecessary packages
    apt-get install -y --no-install-recommends \
      build-essential libjsoncpp-dev checkinstall zlib1g-dev make gcc wget git g++ swig openssl libcurl4-openssl-dev libpthread-stubs0-dev libc6 ca-certificates && \
    rm -rf /var/lib/apt/lists/*

# TODO: Find a way around this installation
# OpenSSL 1.1 is required by the vendor SDK. On bookworm we build it once and cache the layer.
WORKDIR  /usr/local/src/
RUN wget https://www.openssl.org/source/openssl-1.1.1k.tar.gz && \
    tar -xf openssl-1.1.1k.tar.gz
WORKDIR /usr/local/src/openssl-1.1.1k
RUN ./config --prefix=/usr/local/ssl --openssldir=/usr/local/ssl shared zlib && \
    make && \
    make install && \
    echo "\n/usr/local/ssl/lib" >> /etc/ld.so.conf.d/openssl-1.1.1k.conf && \
    ldconfig -v

WORKDIR /go
# ENV GO_VERSION=1.23.5
# RUN wget -P /tmp "https://dl.google.com/go/go${GO_VERSION}.linux-amd64.tar.gz"
# RUN tar -C /usr/local -xzf "/tmp/go${GO_VERSION}.linux-amd64.tar.gz"
# RUN rm "/tmp/go${GO_VERSION}.linux-amd64.tar.gz"
# ENV GOPATH=/go
# ENV PATH=$GOPATH/bin:/usr/local/go/bin:$PATH
# RUN mkdir -p "$GOPATH/src" "$GOPATH/bin" && chmod -R 777 "$GOPATH"

WORKDIR /app

# Use local vendored modules in dev to avoid downloads during image build
ENV GOFLAGS=-mod=vendor
COPY go.mod go.sum ./
COPY vendor/ vendor/

# Copy only what is needed at build-time in dev: the SDK wrapper to run swig
COPY external/rssdkadapter/ external/rssdkadapter/

# Set up vendor SDK runtime deps and generate SWIG bindings (rarely change → excellent cache)
RUN ln -s /app/external/rssdkadapter/bin/libjson-c.so.5.1.0 /app/external/rssdkadapter/bin/libjson-c.so.5
RUN swig -go -cgo -c++ -intgosize 64 -module rssdkadapter /app/external/rssdkadapter/rssdkadapter.i
ENV LD_LIBRARY_PATH=/app/external/rssdkadapter/bin

# Debugging
# RUN go install github.com/go-delve/delve/cmd/dlv@latest
# RUN CGO_ENABLED=1 GOOS=linux go build -gcflags "all=-N -l" -o /camera_listen ./cmd/camera_listen
# CMD ["dlv", "--listen=:4040", "--continue", "--accept-multiclient", "--headless=true", "--api-version=2", "--log", "exec", "/camera_listen" ]

COPY .air.toml .air.toml
# Install Air outside vendor mode so it can query its module
RUN GOFLAGS= go install github.com/air-verse/air@latest

ENV CGO_ENABLED=1
ENV GOOS=linux

# In dev we don't build the binary here. Compose mounts source and Air handles rebuilds.

# TODO: Remove seed and auto migrate
# TODO: Move these steps to another dockerfile

# RUN go build -o ./migrate ./cmd/db/migrate
# CMD ["./migrate"]

# RUN go build -o ./seed ./cmd/db/seed
# CMD ["./seed"]


# CMD ["air"]
# CMD ["./camera_listen"]

