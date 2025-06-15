FROM golang:1.24 AS build
WORKDIR /src
COPY third_party/go-llama.cpp/go.* ./third_party/go-llama.cpp/
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY pkg ./pkg
COPY proto ./proto
RUN CGO_ENABLED=0 go build -o /usr/local/bin/orchestrator ./cmd/orchestrator

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/orchestrator /usr/local/bin/orchestrator
ENTRYPOINT ["/usr/local/bin/orchestrator"]
