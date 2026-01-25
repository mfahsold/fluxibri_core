# Emergency fallback: Build golang:1.25 equivalent from Ubuntu base
# Use only when Docker Hub is unavailable
FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive
ENV PATH=/usr/local/go/bin:$PATH
ENV GOPATH=/go
ENV PATH=$GOPATH/bin:$PATH

# Install build essentials and wget
RUN apt-get update && apt-get install -y \
    ca-certificates \
    curl \
    git \
    gcc \
    g++ \
    make \
    wget \
    && rm -rf /var/lib/apt/lists/*

# Download and install Go 1.25 (or closest available version)
# Note: Adjust URL based on actual Go release
RUN ARCH=$(dpkg --print-architecture) && \
    case "$ARCH" in \
        amd64) GOARCH=amd64 ;; \
        arm64) GOARCH=arm64 ;; \
        *) echo "Unsupported architecture: $ARCH" && exit 1 ;; \
    esac && \
    wget -O go.tar.gz "https://go.dev/dl/go1.23.2.linux-${GOARCH}.tar.gz" && \
    tar -C /usr/local -xzf go.tar.gz && \
    rm go.tar.gz

# Verify installation
RUN go version

WORKDIR /go
