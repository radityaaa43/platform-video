# One image for the api, worker and publisher (compose.yaml picks the command); the api serves the built web app.
FROM node:26-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY api/ /src/api/
RUN npm run build

FROM golang:1.27.4-bookworm AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/api ./cmd/worker ./cmd/publisher

FROM debian:bookworm-slim
# ffmpeg/ffprobe for media imports, posters and assembly; curl for the compose healthcheck.
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg curl ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 app && mkdir -p /data/storage && chown app /data/storage
COPY --from=go /out/ /usr/local/bin/
COPY --from=web /src/web/dist /app/web
USER app
WORKDIR /app
