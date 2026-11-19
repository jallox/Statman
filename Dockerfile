# syntax=docker/dockerfile:1.7

FROM node:22-alpine AS web
ARG PNPM_VERSION=12.5.1
WORKDIR /src
RUN corepack enable && corepack prepare "pnpm@${PNPM_VERSION}" --activate
COPY apps/web/package.json apps/web/pnpm-lock.yaml apps/web/pnpm-workspace.yaml ./apps/web/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm --dir apps/web install --frozen-lockfile
COPY apps/web ./apps/web
RUN mkdir -p apps/server/web \
    && pnpm --dir apps/web build \
    && rm -rf /out/dist \
    && mkdir -p /out \
    && if [ -d apps/server/web/dist ]; then cp -r apps/server/web/dist /out/dist; else cp -r apps/web/dist /out/dist; fi

FROM golang:1.23-bookworm AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /out/dist ./apps/server/web/dist
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" \
      -o /out/statman ./apps/server/cmd/statman

FROM busybox:1.36.1-musl AS busybox

FROM gcr.io/distroless/static-debian12:nonroot AS runtime
WORKDIR /app
COPY --from=busybox /bin/busybox /busybox
COPY --from=go /out/statman /statman
COPY --from=go /src/db/migrations /app/db/migrations
ENV STATMAN_HTTP_ADDR=:8080
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["/busybox", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/healthz"]
ENTRYPOINT ["/statman", "serve"]
