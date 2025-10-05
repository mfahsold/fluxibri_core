FROM golang:1.25 AS build
WORKDIR /src
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama*.a /src/build/
COPY --from=llama-build /src/build/libggml*.a /src/build/
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lllama -lggml -lggml-base -lggml-cpu -lcurl -lgomp -lstdc++ -lm -lpthread -ldl"
ENV PKG_CONFIG_PATH=/usr/lib/pkgconfig
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY pkg ./pkg
COPY proto ./proto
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
RUN go build -trimpath -tags llama -ldflags "-s -w" -o /usr/local/bin/worker_big ./cmd/worker_big

FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /usr/local/bin/worker_big /usr/local/bin/worker_big
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
COPY --from=llama-build /src/build/libllama*.a /usr/local/lib/
COPY --from=llama-build /src/build/libggml*.a /usr/local/lib/
ENTRYPOINT ["/usr/local/bin/worker_big"]
