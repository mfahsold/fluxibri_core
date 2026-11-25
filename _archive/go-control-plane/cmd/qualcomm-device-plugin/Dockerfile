FROM golang:1.23-bookworm AS builder
WORKDIR /app
COPY go.mod ./
COPY main.go ./
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o qualcomm-device-plugin main.go

FROM scratch
COPY --from=builder /app/qualcomm-device-plugin /qualcomm-device-plugin
ENTRYPOINT ["/qualcomm-device-plugin"]
