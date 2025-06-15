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
    poetry run python scripts/osv_scan.py || true

# build Go orchestrator binary
FROM golang:1.24 AS gobuild
WORKDIR /src
COPY third_party/go-llama.cpp/go.* ./third_party/go-llama.cpp/
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY pkg ./pkg
COPY proto ./proto
RUN CGO_ENABLED=0 go build -o /usr/local/bin/orchestrator ./cmd/orchestrator

# ---------- runtime stage ----------------------------------------------
FROM python:3.11-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/orchestrator /usr/local/bin/orchestrator
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/orchestrator"]
