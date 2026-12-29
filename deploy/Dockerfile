# Stage 1: Build embedded Vue 3 Admin Console (native build platform for fast multi-arch)
FROM --platform=$BUILDPLATFORM node:22-alpine AS admin-builder
WORKDIR /src/apps/admin
COPY apps/admin/package*.json ./
RUN npm ci
COPY apps/admin ./
RUN npm run build

# Stage 2: Cross-compile static Go binaries natively for TARGETOS/TARGETARCH
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS go-builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download || true
COPY . .
COPY --from=admin-builder /src/internal/embedfs/admin_dist ./internal/embedfs/admin_dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/openvod-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/openvod-transcoder ./cmd/transcoder

# Stage 3: Minimal non-root runtime image with FFmpeg & Healthcheck
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata ffmpeg wget \
    && addgroup -g 10001 -S openvod && adduser -u 10001 -S -G openvod openvod
WORKDIR /app
COPY --from=go-builder /out/openvod-server /usr/local/bin/openvod-server
COPY --from=go-builder /out/openvod-transcoder /usr/local/bin/openvod-transcoder
COPY --chown=openvod:openvod themes ./themes
COPY --chown=openvod:openvod plugins ./plugins
COPY --chown=openvod:openvod store ./store
COPY --chown=openvod:openvod migrations ./migrations
COPY --chown=openvod:openvod config.example.yaml ./config.yaml
RUN mkdir -p /app/data/media /app/data/uploads && chown -R openvod:openvod /app/data

USER openvod
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/api/v1/health > /dev/null || exit 1
ENTRYPOINT ["openvod-server", "-config", "/app/config.yaml"]
