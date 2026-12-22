# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/cards ./cmd/app

FROM alpine:3.22
# tzdata — локальные даты в статистике (time.Local); ca-certificates —
# HTTPS переводчика, Яндекс OAuth и туннеля; curl — только для скачивания
# CLI Probross на этапе сборки
RUN apk add --no-cache ca-certificates tzdata curl \
    && adduser -D -H -u 10001 app

# CLI Probross — туннель наружу работает внутри контейнера,
# а не в SSH-сессии (https://probross.ru/docs.html#cli-install)
ARG TARGETARCH=amd64
RUN curl -fsSL "https://probross.ru/cli/linux/${TARGETARCH}/probross" \
        -o /usr/local/bin/probross \
    && chmod +x /usr/local/bin/probross \
    && apk del curl \
    && probross --help > /dev/null

ENV HOST=0.0.0.0 \
    PORT=3000 \
    DB_PATH=/data/app.db
COPY --from=build /out/cards /usr/local/bin/cards
COPY scripts/docker-entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh \
    && mkdir -p /data && chown app:app /data
USER app
VOLUME /data
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:3000/api/health || exit 1
ENTRYPOINT ["entrypoint.sh"]
