FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party/go-llama.cpp ./third_party/go-llama.cpp
RUN go mod download
COPY cmd/energy_manager ./cmd/energy_manager
RUN go build -o /energy_manager ./cmd/energy_manager

FROM debian:bookworm-slim
COPY --from=build /energy_manager /energy_manager
ENTRYPOINT ["/energy_manager"]
