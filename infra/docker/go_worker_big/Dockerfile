FROM golang:1.24 AS build
WORKDIR /src
RUN apt-get update && apt-get install -y git && \
    git clone https://github.com/ggerganov/llama.cpp.git /src/llama.cpp
ENV CGO_ENABLED=1
# CGO_CFLAGS must reference /src/llama.cpp because the source is cloned there
# during this build stage.
ENV CGO_CFLAGS=-I/src/llama.cpp
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN go build -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
ENTRYPOINT ["/worker_big"]
