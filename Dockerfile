# syntax=docker/dockerfile:1

# The compiler runs on the builder machine and cross-compiles a static
# binary. The final stage is distroless static: CA certificates, zone data,
# and a non-root user, with no shell and no package manager.
FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS web

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags='-s -w' -o /out/nook ./cmd/nook \
    && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot AS prod

COPY --from=build --chown=65532:65532 /out/nook /app/nook
# A new named volume copies this directory, including ownership, on first use.
COPY --from=build --chown=65532:65532 /out/data /data

VOLUME /data
ENV NOOK_PORT=8080 \
    NOOK_DATA_DIR=/data \
    NOOK_DEFAULT_LOCALE=en \
    NOOK_DEFAULT_TIMEZONE=UTC \
    TZ=UTC
EXPOSE 8080
USER 65532:65532

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/app/nook", "healthcheck"]

ENTRYPOINT ["/app/nook"]
