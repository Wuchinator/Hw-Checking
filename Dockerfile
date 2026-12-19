# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
ARG VERSION=dev
# Public URL of the server: baked into the Windows agent so it knows where to upload.
ARG SERVER_URL=http://localhost:8080
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/hardcheck-dev/hardcheck/internal/app.Version=${VERSION}" \
      -o /out/hardcheck-server ./cmd/server \
 && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
      -ldflags "-s -w -X main.serverURL=${SERVER_URL}" \
      -o /out/downloads/hardcheck-agent.exe ./cmd/agent \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hardcheck-server /app/hardcheck-server
COPY --from=build /out/downloads /app/downloads
# Owned by the nonroot user so a fresh named volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data

ENV HC_HTTP_ADDR=:8080 \
    HC_DATA_DIR=/data \
    HC_DOWNLOADS_DIR=/app/downloads \
    HC_LOG_FORMAT=json
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot

HEALTHCHECK --interval=30s --timeout=3s --retries=3 CMD ["/app/hardcheck-server", "healthcheck"]
ENTRYPOINT ["/app/hardcheck-server"]
