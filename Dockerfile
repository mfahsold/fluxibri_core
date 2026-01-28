# Build stage
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder

COPY --from=tonistiigi/xx:1.6.1 / /

ARG TARGETPLATFORM
RUN apk add --no-cache git build-base clang lld
RUN xx-apk add --no-cache gcc musl-dev

WORKDIR /app

# Copy dependency files first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the source
COPY . .

# Generate protos if needed (optional, assuming they are in repo)
# RUN bash scripts/generate/generate_proto.sh

# Build the main binary
RUN xx-go build -o /go/bin/fluxibri -v ./cmd/fluxibri

# Final stage
FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata

COPY --from=builder /go/bin/fluxibri /app/fluxibri

# Metadata and configuration
LABEL Name=fluxibri Version=1.0.0
EXPOSE 3000

ENTRYPOINT ["/app/fluxibri"]
