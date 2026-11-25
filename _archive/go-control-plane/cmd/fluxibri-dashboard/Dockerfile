FROM golang:1.24-alpine AS builder

WORKDIR /app

# Copy source code first so go mod tidy sees imports
COPY cmd/fluxibri-dashboard/ ./

# Run go mod tidy to generate go.sum and download deps
RUN go mod tidy

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -o dashboard .

FROM alpine:latest

WORKDIR /app

# Install dependencies
RUN apk add --no-cache curl kubectl jq

# Install zrok
RUN curl -L https://github.com/openziti/zrok/releases/download/v0.4.42/zrok_0.4.42_linux_amd64.tar.gz -o zrok.tar.gz && \
    tar -xzf zrok.tar.gz && \
    mv zrok /usr/local/bin/ && \
    rm zrok.tar.gz

COPY --from=builder /app/dashboard .
COPY zrok-publisher.sh .
RUN chmod +x zrok-publisher.sh

EXPOSE 8080

CMD ["./dashboard"]
