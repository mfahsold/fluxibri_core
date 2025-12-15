FROM golang:1.24-alpine AS builder

WORKDIR /build

# Set GOTOOLCHAIN to allow newer Go versions
ENV GOTOOLCHAIN=auto

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY cmd/axera-device-plugin/ ./cmd/axera-device-plugin/

# Build the device plugin
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build \
    -ldflags="-w -s" \
    -o axera-device-plugin \
    ./cmd/axera-device-plugin/main.go

# Final minimal image
FROM alpine:3.19

# Install minimal runtime dependencies
RUN apk add --no-cache ca-certificates

# Copy binary
COPY --from=builder /build/axera-device-plugin /usr/bin/axera-device-plugin

# Run as non-root where possible (device plugin needs access to /var/lib/kubelet)
USER root

ENTRYPOINT ["/usr/bin/axera-device-plugin"]
