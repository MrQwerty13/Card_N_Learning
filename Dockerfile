# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/cards ./cmd/app

FROM alpine:3.22
# tzdata — локальные даты в статистике (time.Local); ca-certificates — HTTPS переводчика
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 app
ENV HOST=0.0.0.0 \
    PORT=8080 \
    DB_PATH=/data/app.db
COPY --from=build /out/cards /usr/local/bin/cards
RUN mkdir -p /data && chown app:app /data
USER app
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1
ENTRYPOINT ["cards"]
