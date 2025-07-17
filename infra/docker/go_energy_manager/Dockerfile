FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/energy_manager ./cmd/energy_manager
COPY pkg ./pkg
COPY proto ./proto

COPY third_party/llama.cpp ./third_party/llama.cpp

RUN go build -trimpath -ldflags "-s -w" -o /energy_manager ./cmd/energy_manager

FROM debian:bookworm-slim
COPY --from=build /energy_manager /energy_manager
ENTRYPOINT ["/energy_manager"]
