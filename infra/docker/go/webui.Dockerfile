FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/webui ./cmd/webui
COPY webui/static ./webui/static
COPY pkg ./pkg
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o /usr/local/bin/webui ./cmd/webui

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/webui /usr/local/bin/webui
COPY --from=build /src/webui/static /app/webui/static
WORKDIR /app
ENTRYPOINT ["/usr/local/bin/webui"]
