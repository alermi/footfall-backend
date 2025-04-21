# syntax=docker/dockerfile:1
# FROM ubuntu:20.04
# FROM golang:bullseye
FROM golang:1.24.0-bookworm
# RUN  apk add build-base

RUN apt-get update
# TODO: Get rid of unnecessary packages
RUN apt-get install -y build-essential libjsoncpp-dev checkinstall zlib1g-dev make gcc wget git g++ swig openssl libcurl4-openssl-dev build-essential libpthread-stubs0-dev libc6

# TODO: Find a way around this installation
WORKDIR  /usr/local/src/
RUN wget https://www.openssl.org/source/openssl-1.1.1k.tar.gz
RUN tar -xf openssl-1.1.1k.tar.gz
WORKDIR /usr/local/src/openssl-1.1.1k
RUN ./config --prefix=/usr/local/ssl --openssldir=/usr/local/ssl shared zlib
RUN make
RUN make install
RUN echo "\n/usr/local/ssl/lib" >> /etc/ld.so.conf.d/openssl-1.1.1k.conf
RUN ldconfig -v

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
# RUN apt-get install postgresql-client -y
# RUN psql --version  
# RUN service postgresql status
# RUN -u postgres psql
WORKDIR /app

COPY internal/ internal/
COPY external/ external/
COPY cmd/ cmd/

# Download Go modules
COPY go.mod go.sum ./
RUN go mod download

# RUN ln -s /app/cmd/camera_listen/libjson-c.so.5.1.0 /app/cmd/camera_listen/libjsonc.so
RUN ln -s /app/external/rssdkadapter/bin/libjson-c.so.5.1.0 /app/external/rssdkadapter/bin/libjson-c.so.5

# Compile the jsoncpp.cpp file
# RUN g++ -std=c++11 -fPIC -shared -o /app/cmd/camera_listen/libjsoncpp.so /app/cmd/camera_listen/jsonwrapper/jsoncpp.cpp
# RUN g++ -std=c++11 -fPIC -shared -o /app/cmd/camera_listen/rssdkwrapper/libjsoncpp.so /app/cmd/camera_listen/jsonwrapper/jsoncpp.cpp

RUN swig -go -cgo -c++ -intgosize 64 -module rssdkadapter /app/external/rssdkadapter/rssdkadapter.i
ENV LD_LIBRARY_PATH=/app/external/rssdkadapter/bin

# ENV DB_USER=postgres


# Debugging
# RUN go install github.com/go-delve/delve/cmd/dlv@latest
# RUN CGO_ENABLED=1 GOOS=linux go build -gcflags "all=-N -l" -o /camera_listen ./cmd/camera_listen
# CMD ["dlv", "--listen=:4040", "--continue", "--accept-multiclient", "--headless=true", "--api-version=2", "--log", "exec", "/camera_listen" ]

COPY tmp/ tmp/
COPY .air.toml .air.toml
RUN go install github.com/air-verse/air@latest
# RUN curl -fLo install.sh https://raw.githubusercontent.com/cosmtrek/air/master/install.sh \
    # && chmod +x install.sh && sh install.sh && cp ./bin/air /bin/air

ENV CGO_ENABLED=1
ENV GOOS=linux
# Build
RUN go build -o ./camera_listen ./cmd/camera_listen

# TODO: Remove seed and auto migrate
# TODO: Move these steps to another dockerfile

# RUN go build -o ./migrate ./cmd/db/migrate
# CMD ["./migrate"]

# RUN go build -o ./seed ./cmd/db/seed
# CMD ["./seed"]


# CMD ["air"]
# CMD ["./camera_listen"]

