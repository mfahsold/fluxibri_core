FROM golang:1.24 AS build
WORKDIR /src
# copy the llama.cpp submodule instead of cloning it
COPY llama.cpp /src/llama.cpp
# CGO_CFLAGS must reference /src/llama.cpp because the source is copied into
# that directory during the build stage.
ENV CGO_ENABLED=1 \
    CGO_CFLAGS=-I/src/llama.cpp
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -o /usr/local/bin/worker_small ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_small /usr/local/bin/worker_small
ENTRYPOINT ["/usr/local/bin/worker_small"]
