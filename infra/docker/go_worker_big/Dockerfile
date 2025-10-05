# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama*.a /src/build/
COPY --from=llama-build /src/build/libggml*.a /src/build/
ENV CGO_ENABLED=1
ENV CGO_CFLAGS=-I/src/third_party/llama.cpp
ENV CGO_LDFLAGS="-L/src/build -lllama -lggml -lggml-base -lggml-cpu -lcurl -lgomp -lstdc++ -lm -lpthread -ldl"
ENV PKG_CONFIG_PATH=/usr/lib/pkgconfig
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN mkdir -p /usr/lib/pkgconfig && cat <<'EOF' >/usr/lib/pkgconfig/llama.pc
prefix=/src
libdir=${prefix}/build
includedir=${prefix}/third_party/llama.cpp

Name: llama
Description: Fluxibri llama static library
Version: 0
Libs: -L${libdir} -lllama -lggml -lggml-base -lggml-cpu -lcurl -lgomp -lstdc++ -lm -lpthread -ldl
Cflags: -I${includedir}/include -I${includedir}/common -I${includedir}/ggml/include
EOF
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -tags llama -ldflags "-s -w" -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
COPY --from=llama-build /src/build/libllama*.a /usr/local/lib/
COPY --from=llama-build /src/build/libggml*.a /usr/local/lib/
ENTRYPOINT ["/worker_big"]
