ARG BASE_IMAGE=fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Code & Proto nachziehen
COPY ./fluxibri ./fluxibri
COPY ./scripts ./scripts
COPY ./proto ./proto
COPY ./docs ./docs
RUN poetry run python -m scripts.gen_proto && \
    rm -rf fluxibri/*/__pycache__ && \
    poetry run python scripts/gen_doc_index.py && \
    poetry run python scripts/osv_scan.py || true

# build Go worker binary
FROM golang:1.24 AS gobuild
WORKDIR /src
# use the included submodule instead of cloning llama.cpp
COPY third_party/go-llama.cpp/llama.cpp /src/llama.cpp
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lbinding"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -o /usr/local/bin/worker_small ./cmd/worker_small

# ---------- runtime stage ----------------------------------------------
FROM python:3.11-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/worker_small /usr/local/bin/worker_small
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/worker_small"]
