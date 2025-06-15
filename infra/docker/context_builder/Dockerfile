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

# build Go context builder binary
FROM golang:1.24 AS gobuild
WORKDIR /src
# include third_party go module files for local replace directives
COPY third_party/go-llama.cpp/go.* ./third_party/go-llama.cpp/
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/context_builder ./cmd/context_builder
RUN go build -o /usr/local/bin/context_builder ./cmd/context_builder

# ---------- runtime stage ----------------------------------------------
FROM python:3.11-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/context_builder /usr/local/bin/context_builder
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/context_builder"]
