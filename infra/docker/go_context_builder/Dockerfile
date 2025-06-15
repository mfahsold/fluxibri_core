FROM golang:1.24 AS build
WORKDIR /src
COPY third_party/go-llama.cpp/go.* ./third_party/go-llama.cpp/
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/context_builder ./cmd/context_builder
RUN go build -o /context_builder ./cmd/context_builder

FROM debian:bookworm-slim
COPY --from=build /context_builder /context_builder
ENTRYPOINT ["/context_builder"]
