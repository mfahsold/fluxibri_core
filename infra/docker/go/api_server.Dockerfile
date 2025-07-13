FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/api_server ./cmd/api_server
COPY pkg ./pkg
COPY proto ./proto
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o /usr/local/bin/api_server ./cmd/api_server

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/api_server /usr/local/bin/api_server
ENTRYPOINT ["/usr/local/bin/api_server"]
