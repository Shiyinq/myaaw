# Build from the repository root:
#   docker build -f webui/Dockerfile -t myaaw-webui .
#   docker run -p 6369:6369 -e MYAAW_API_BASE_URL=http://host.docker.internal:16369 myaaw-webui

# Stage 1: Build the static SvelteKit + PWA bundle
FROM node:24-alpine AS webui-builder

WORKDIR /src/webui

COPY webui/package*.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci

COPY webui/ ./
RUN NODE_OPTIONS="--max-old-space-size=1536" npm run build

# Stage 2: Build the Myaaw Go binary (serves static WebUI + /api reverse proxy)
FROM golang:1.26-bookworm AS go-builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc \
    libportaudio2 \
    portaudio19-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -ldflags "-s -w" -o /out/myaaw ./cmd/myaaw

# Stage 3: Minimal runtime (no Node.js required)
FROM debian:bookworm-slim AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    libportaudio2 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=go-builder /out/myaaw /usr/local/bin/myaaw
COPY --from=webui-builder /src/webui/build /app/webui

ENV HOST=0.0.0.0
ENV MYAAW_API_BASE_URL=http://localhost:16369

EXPOSE 6369

CMD ["myaaw", "webui", "run", "--dir", "/app/webui", "--port", "6369"]
