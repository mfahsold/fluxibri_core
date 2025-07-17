FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY cmd/context_builder ./cmd/context_builder
COPY pkg ./pkg
RUN go build -trimpath -ldflags "-s -w" -o /context_builder ./cmd/context_builder

FROM debian:bookworm-slim
COPY --from=build /context_builder /context_builder
ENTRYPOINT ["/context_builder"]
