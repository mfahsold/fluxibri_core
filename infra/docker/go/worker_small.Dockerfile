FROM golang:1.25 AS build
WORKDIR /src
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama.a /src/build/libllama.a
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lllama -lcurl"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -trimpath -ldflags "-s -w" -o /usr/local/bin/worker_small ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_small /usr/local/bin/worker_small
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
COPY --from=llama-build /src/build/libllama.a /usr/local/lib/libllama.a
ENTRYPOINT ["/usr/local/bin/worker_small"]
