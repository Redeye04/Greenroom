# Stage 1: Build React + Vite frontend
FROM node:24-alpine AS web-builder
RUN corepack enable && corepack prepare pnpm@latest --activate
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml* ./
RUN pnpm install
COPY web/ ./
RUN pnpm build

# Stage 2: Build single static Go binary with embedded web assets
FROM golang:1.24-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . ./
RUN rm -rf internal/webui/dist && mkdir -p internal/webui/dist
COPY --from=web-builder /src/web/dist/ ./internal/webui/dist/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/greenroom ./cmd/greenroom

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /out/greenroom /usr/local/bin/greenroom
RUN mkdir -p /data/uploads
ENV GREENROOM_ADDR=:8080
ENV GREENROOM_DB_DRIVER=sqlite
ENV GREENROOM_DB_DSN=/data/greenroom.db
ENV GREENROOM_STORAGE_DIR=/data/uploads
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["greenroom"]
CMD ["serve"]
