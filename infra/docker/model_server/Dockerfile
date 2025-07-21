FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/model_server ./cmd/model_server
COPY proto ./proto
RUN go build -trimpath -ldflags "-s -w" -o /model_server ./cmd/model_server

FROM debian:bookworm-slim
COPY --from=build /model_server /model_server
ENTRYPOINT ["/model_server"]
