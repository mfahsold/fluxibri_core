# Dockerfile for the axera-worker service
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum files to download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the entire project source
COPY . .

# Build the axera-worker binary
RUN CGO_ENABLED=0 GOOS=linux go build -v -o /app/axera-worker ./cmd/axera-worker

# --- Final Stage ---
FROM alpine:latest

WORKDIR /root/

# Copy the binary from the builder stage
COPY --from=builder /app/axera-worker .

# Expose the gRPC port
EXPOSE 50052

# Command to run the worker
CMD ["./axera-worker"]
