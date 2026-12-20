FROM node:24-alpine AS web-builder

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS go-builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hitokotogo ./cmd/hitokotogo

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app
COPY --from=go-builder /out/hitokotogo /app/hitokotogo
COPY .env.exp /app/.env.example
RUN mkdir -p /app/data && chown -R app:app /app

USER app
ENV APP_ENV=production DATA_DIR=/app/data
EXPOSE 8080
VOLUME ["/app/data"]

ENTRYPOINT ["/app/hitokotogo"]
