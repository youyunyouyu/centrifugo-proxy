# Dockerfile for centrifugo-proxy
# Multi-stage build producing a minimal distroless image.

# ---- builder stage ----
FROM golang:1.27-alpine AS builder

WORKDIR /src

# Copy module files first for better layer caching.
COPY go.mod go.sum ./
RUN go mod download

# Copy source.
COPY . .

# Build statically linked binary.
# -trimpath strips local paths, -ldflags strips debug symbols.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags='-s -w' \
    -o /out/centrifugo-proxy ./cmd/centrifugo-proxy

# ---- runtime stage ----
# distroless/static:nonroot — static binary, no shell, runs as unprivileged user.
FROM gcr.io/distroless/static:nonroot

WORKDIR /app

COPY --from=builder /out/centrifugo-proxy /app/centrifugo-proxy

# Copy example config into image as a starting point.
COPY --from=builder /src/configs /app/configs

# 9000 = gRPC Proxy, 9001 = Admin HTTP, 9090 = Prometheus Metrics.
EXPOSE 9000 9001 9090

USER nonroot:nonroot

# JSON logs go to stdout so Docker can collect them.
ENTRYPOINT ["/app/centrifugo-proxy"]
CMD ["serve", "--config", "/app/configs/config.example.yaml"]
