FROM node:22-alpine AS web-builder
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.work ./
COPY shared/go.mod ./shared/
COPY server/go.mod server/go.sum ./server/
COPY client/go.mod client/go.sum ./client/
RUN go mod download

COPY shared/ ./shared/
COPY server/ ./server/
COPY --from=web-builder /web/dist ./server/internal/webui/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/clouddrive-server ./server/cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 clouddrive
WORKDIR /app
COPY --from=builder /out/clouddrive-server /app/clouddrive-server
RUN mkdir -p /data && chown -R clouddrive:clouddrive /data

USER clouddrive
EXPOSE 8080
ENV CLOUDDRIVE_ADDR=:8080
ENV CLOUDDRIVE_DATA_DIR=/data

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/clouddrive-server"]
CMD ["serve"]
