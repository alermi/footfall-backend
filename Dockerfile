# syntax=docker/dockerfile:1.6

# CAMERA_SDK=no-rssdk builds without the camera SDK, for machines that can't pull its image. BuildKit builds
# only the stages a target needs, so the private image is never pulled then.
ARG CAMERA_SDK=rssdk

# The RaySharp SDK is proprietary, so its libraries and headers come from a private image instead of the repo
FROM ghcr.io/alermi/rssdk:1 AS rssdk

FROM golang:1.25.14-bookworm AS base-common

RUN apt-get update && \
    apt-get install -y build-essential make gcc wget git g++ swig libcurl4-openssl-dev jq && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /app

ENV CGO_ENABLED=1
ENV GOOS=linux

FROM base-common AS base-rssdk

# Copy the source code. Note the slash at the end, as explained in
# https://docs.docker.com/reference/dockerfile/#copy
# Copy only the SDK first to maximize cache for SWIG step
COPY external/rssdkadapter/ external/rssdkadapter/
COPY --from=rssdk / external/rssdkadapter/

RUN ln -s /app/external/rssdkadapter/bin/libjson-c.so.5.1.0 /app/external/rssdkadapter/bin/libjson-c.so.5

RUN swig -go -cgo -c++ -intgosize 64 -module rssdkadapter /app/external/rssdkadapter/rssdkadapter.i
ENV LD_LIBRARY_PATH=/app/external/rssdkadapter/bin

# The norssdk tag builds internal/rssdkwrapper's stub in place of the code that needs the SDK
FROM base-common AS base-no-rssdk
ENV GOFLAGS=-tags=norssdk

FROM base-${CAMERA_SDK} AS base

# ----------------------------
# Dev target (Air)
# ----------------------------
FROM base AS dev
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY .air.toml .air.toml
#TODO: Change this to latest after we upgrade the go version to latest
RUN go install github.com/air-verse/air@v1.62.0

# Build db clear tool for dev target only
COPY internal/ internal/
COPY cmd/ cmd/
RUN go build -o ./clear ./cmd/db/clear
RUN go build -o ./seed ./cmd/db/seed
RUN go build -o ./migrate ./cmd/db/migrate

# --------------------------------
# Build using downloaded modules
# --------------------------------
FROM base AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY cmd/ cmd/
RUN go build -o ./camera_listen ./cmd/camera_listen
RUN go build -o ./camera_proxy_worker ./cmd/camera_proxy_worker
RUN go build -o ./migrate ./cmd/db/migrate

# ----------------------------
# Check target (goimports + go vet)
# ----------------------------
# goimports and go vet don't need the SDK, so make check works on machines that can't pull its image.
# vet then skips the real rssdkwrapper.go, but the test targets still compile it with the SDK.
FROM base-no-rssdk AS check
WORKDIR /app
RUN go install golang.org/x/tools/cmd/goimports@v0.30.0
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY cmd/ cmd/
# Files saved on Windows can have CRLF line endings, which goimports reports as unformatted
# goimports checks gofmt's formatting too, and -local keeps the module's own imports in a group after third-party ones.
# goimports -l exits 0 even when it lists files. Assigning its output first keeps its exit status, so parse errors still fail.
RUN find internal cmd -name '*.go' -exec sed -i 's/\r$//' {} + && \
    unformatted="$(goimports -l -local github.com/alermi/footfall-backend internal cmd)" && \
    echo "$unformatted" && \
    test -z "$unformatted"
# The cache mount keeps reruns fast; build has none because test relies on build's baked compile cache.
# Skips external/: vet flags unsafe.Pointer use in the SWIG-generated adapter.
RUN --mount=type=cache,target=/root/.cache/go-build go vet ./internal/... ./cmd/...

# ----------------------------
# Test tools (gotestsum)
# ----------------------------
FROM base AS test-tools
RUN go install gotest.tools/gotestsum@v1.13.0

# ----------------------------
# Test target (adds bootstrap script)
# ----------------------------
FROM build AS test
COPY --from=test-tools /go/bin/gotestsum /go/bin/gotestsum
COPY scripts/ scripts/
RUN sed -i 's/\r$//' scripts/*.sh && chmod +x scripts/*.sh

# ----------------------------
# Debug tools (Delve)
# ----------------------------
FROM base AS debug-tools
RUN go install github.com/go-delve/delve/cmd/dlv@v1.26.0

# ----------------------------
# Debug target (adds Delve)
# ----------------------------
FROM test AS debug
COPY --from=debug-tools /go/bin/dlv /go/bin/dlv

# ----------------------------
# Setup target (generates local env files, no SDK)
# ----------------------------
FROM debian:bookworm-slim AS setup
RUN apt-get update && \
    apt-get install -y --no-install-recommends curl jq && \
    rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY scripts/ scripts/
RUN sed -i 's/\r$//' scripts/*.sh && chmod +x scripts/*.sh

# ----------------------------
# Runtime target (binaries + SDK libraries)
# ----------------------------
FROM debian:bookworm-slim AS runtime
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates libcurl4 wget && \
    rm -rf /var/lib/apt/lists/*
WORKDIR /app
# A no-rssdk build has no bin/ to copy, so production can't be built without the SDK
COPY --from=build /app/external/rssdkadapter/bin/ external/rssdkadapter/bin/
COPY --from=build /app/camera_listen /app/camera_proxy_worker /app/migrate ./
ENV LD_LIBRARY_PATH=/app/external/rssdkadapter/bin
RUN groupadd --gid 10001 app && \
    useradd --uid 10001 --gid app --no-log-init app
USER app

