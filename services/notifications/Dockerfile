# ════════════════════════════════════════════════════════════════
#  Auth Service — Multi-stage Dockerfile
#  Targets: deps | build | production | development
# ════════════════════════════════════════════════════════════════

# ── Stage 1: Module cache ────────────────────────────────────────
FROM golang:1.22-alpine AS deps
WORKDIR /app
RUN apk add --no-cache git ca-certificates tzdata curl
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# ── Stage 2: Compile binary ──────────────────────────────────────
FROM deps AS build
COPY . .
ARG BUILD_SHA=dev
ARG BUILD_TIME
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
      -ldflags="-s -w \
        -X main.BuildSHA=${BUILD_SHA} \
        -X 'main.BuildTime=${BUILD_TIME}'" \
      -trimpath \
      -o /bin/notifications-service \
      ./cmd/server

# ── Stage 3: Minimal production image ────────────────────────────
FROM scratch AS production
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /bin/notifications-service /notifications-service
ENV TZ=Asia/Tokyo
USER 65534:65534
EXPOSE 8004
ENTRYPOINT ["/notifications-service"]

# ── Stage 4: Development with Air hot-reload ─────────────────────
FROM deps AS development
WORKDIR /app
RUN go install github.com/air-verse/air@v1.52.0
COPY . .
EXPOSE 8004
CMD ["air", "-c", ".air.toml"]
