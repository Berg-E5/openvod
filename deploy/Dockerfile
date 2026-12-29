# Stage 1: Build embedded Vue 3 Admin Console
FROM node:22-alpine AS admin-builder
WORKDIR /src/apps/admin
COPY apps/admin/package*.json ./
RUN npm ci
COPY apps/admin ./
RUN npm run build

# Stage 2: Build static Go binaries (server + transcoder)
FROM golang:1.25-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download || true
COPY . .
COPY --from=admin-builder /src/internal/embedfs/admin_dist ./internal/embedfs/admin_dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/openvod-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/openvod-transcoder ./cmd/transcoder

# Stage 3: Minimal runtime image with FFmpeg
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata ffmpeg
WORKDIR /app
COPY --from=go-builder /out/openvod-server /usr/local/bin/openvod-server
COPY --from=go-builder /out/openvod-transcoder /usr/local/bin/openvod-transcoder
COPY themes ./themes
COPY plugins ./plugins
COPY store ./store
COPY config.example.yaml ./config.yaml
EXPOSE 8080
ENTRYPOINT ["openvod-server", "-config", "/app/config.yaml"]
