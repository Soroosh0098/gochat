FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
ENV NEXT_TELEMETRY_DISABLED=1
RUN npm run build

FROM golang:1.27.5-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum licenses_embed.go LICENSE NOTICE ./
COPY licenses/ licenses/
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=frontend /src/web/out/ web/out/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gochat ./cmd/gochat && mkdir -p /data && touch /data/.keep

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /gochat /gochat
COPY --from=backend --chown=65532:65532 /data /data
COPY LICENSE NOTICE /usr/share/licenses/gochat/
COPY licenses/ /usr/share/licenses/gochat/
ENV GOCHAT_ADDR=0.0.0.0:8080 GOCHAT_DATA_DIR=/data
WORKDIR /data
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/gochat"]
