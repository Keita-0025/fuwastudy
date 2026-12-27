# Stage 1: Build React (Vite + TypeScript + PWA)
FROM node:22-alpine AS web-builder
WORKDIR /src/apps/web
RUN corepack enable && corepack prepare pnpm@9.15.9 --activate
COPY apps/web/package.json apps/web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY apps/web/ ./
RUN pnpm build

# Stage 2: Build Go API server
FROM golang:1.27-alpine AS api-builder
WORKDIR /src/apps/api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/fuwastudy-server ./cmd/server

# Stage 3: Single-service lightweight runtime (API + same-origin SPA)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 appuser
WORKDIR /app
COPY --from=api-builder /out/fuwastudy-server /app/fuwastudy-server
COPY --from=web-builder /src/apps/web/dist /app/web/dist
COPY content /app/content

ENV PORT=8080
ENV CONTENT_DIR=/app/content
ENV WEB_DIST_DIR=/app/web/dist
ENV LOCAL_STORAGE_DIR=/app/.data/storage

RUN mkdir -p /app/.data/storage && chown -R appuser:appuser /app
USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/fuwastudy-server"]
