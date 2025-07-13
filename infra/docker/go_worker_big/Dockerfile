FROM golang:1.24 AS build
WORKDIR /src
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama.a /src/build/libllama.a
ENV CGO_ENABLED=1
ENV CGO_CFLAGS=-I/src/third_party/llama.cpp
ENV CGO_LDFLAGS="-L/src/build -lllama"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN go build -ldflags="-s -w" -trimpath -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
COPY --from=llama-build /src/build/libllama.a /usr/local/lib/libllama.a
ENTRYPOINT ["/worker_big"]
