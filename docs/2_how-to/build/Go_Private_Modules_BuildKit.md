---
title: "Building Private Go Modules with BuildKit"
summary: "Guidance on using SSH forwarding and GOPRIVATE for building private Go modules."
updated: 2026-01-13
---

# Overview

When building Go projects that depend on private modules (e.g., within the same organization), you need to ensure that the build container has access to your SSH credentials to fetch those dependencies. BuildKit provides a secure way to forward SSH agents.

## 1. Configure `GOPRIVATE`


In your `Dockerfile`, ensuring `GOPRIVATE` is set correctly is crucial so that the Go toolchain knows which modules should not be fetched from the public proxy.

```dockerfile
# Dockerfile
ARG GOPRIVATE="github.com/your-org/*"
ENV GOPRIVATE=$GOPRIVATE
```

Or pass it as a build argument:

```bash
docker buildx build --build-arg GOPRIVATE="github.com/fluxibri/*" ...
```

## 2. Mount SSH Agent in Dockerfile

You must mount the SSH socket in the `RUN` instruction that downloads modules.

```dockerfile
# syntax=docker/dockerfile:1

FROM golang:1.21-alpine AS builder

WORKDIR /app

# Install git and openssh-client (required for fetching)
RUN apk add --no-cache git openssh-client

# Configure git to use ssh instead of https
RUN git config --global url."git@github.com:".insteadOf "https://github.com/"

# Initialize known_hosts (optional but recommended for non-interactive builds)
RUN mkdir -p -m 0600 ~/.ssh && \
    ssh-keyscan github.com >> ~/.ssh/known_hosts

# Copy go.mod and go.sum
COPY go.mod go.sum ./

# Download dependencies using the forwarded SSH agent
# --mount=type=ssh is the key part here!
RUN --mount=type=ssh go mod download

COPY . .
RUN go build -o myapp .
```

## 3. Invoke Build with SSH Forwarding

When running the build command, you must explicitly pass the `--ssh` flag.

```bash
# Forward your default SSH agent
docker buildx build --ssh default -t my-image .
```

Ensure your local SSH agent is running and has your key added:

```bash
eval $(ssh-agent)
ssh-add ~/.ssh/id_rsa
```

## 4. BuildKit Configuration (`buildkitd.toml`)


No specific `buildkitd.toml` changes are usually required for the *client* side SSH forwarding to work, as the forward happens over the gRPC connection. However, ensuring your BuildKit builder is properly configured to allow this is good practice.

If you are setting up a remote builder, ensure `max-parallelism` and other resource limits don't starve the connection.

## Troubleshooting

- **"fatal: could not read Username for 'https://github.com': terminal prompts disabled"**:

  - This usually means `go get` tried to use HTTPS. Ensure `git config ... insteadOf` is set, OR `GOPRIVATE` is correct so it doesn't hit the proxy (which might fall back to HTTPS).
  - Also ensure `--mount=type=ssh` is present on the `RUN` line.

- **"ssh: handshake failed" / "permission denied (publickey)"**:
  - Check if `docker buildx build --ssh default` was used.
  - Verify `ssh-add -l` shows your key.
