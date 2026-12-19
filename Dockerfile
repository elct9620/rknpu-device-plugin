FROM docker.io/golang:1.27-alpine AS builder
WORKDIR /src
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /rknpu-device-plugin .

# The binary is static and talks gRPC only over unix sockets, so it needs no OS,
# libraries or CA certificates; everything it touches is mounted by the DaemonSet.
FROM scratch
COPY --from=builder /rknpu-device-plugin /rknpu-device-plugin
ENTRYPOINT ["/rknpu-device-plugin"]
