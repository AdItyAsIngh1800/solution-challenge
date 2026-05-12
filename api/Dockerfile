# syntax=docker/dockerfile:1.7
#
# Multi-stage build for the Bias Firewall API.
#
# Stage 1: golang:alpine compiles a static binary (CGO_ENABLED=0) so the
#          runtime stage doesn't need glibc.
# Stage 2: gcr.io/distroless/static-debian12:nonroot — no shell, no package
#          manager, runs as a non-root user. Image is ~25 MB and exposes a
#          minimal attack surface (no apt, curl, busybox to pivot from).
#
# Build:
#   docker build -f api/Dockerfile -t bias-firewall-api:dev api/
#
# Run (override env to match your environment):
#   docker run --rm -p 8080:8080 \
#     -e APP_ENV=development \
#     -e DATABASE_URL=postgres://… \
#     -e REDIS_URL=redis://… \
#     -e CLERK_SECRET_KEY=sk_test_… \
#     -e OTEL_DISABLED=true \
#     bias-firewall-api:dev
#
# The image entrypoint runs cmd/server. Other binaries (cmd/audit-archive)
# get their own Dockerfile in a follow-up so the production server image
# stays minimal — no audit-archive code paths shipped on the hot path.

# ---- build stage --------------------------------------------------------
FROM golang:1.25-alpine AS build

WORKDIR /src

# Cache module downloads as a discrete layer — only invalidated when
# go.mod / go.sum change, not on every source edit.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

COPY . .

# - CGO_ENABLED=0: static binary so the distroless/static image has nothing
#   to link against.
# - -trimpath: strip absolute paths from compiled binaries for reproducible
#   builds (helps Trivy and Sigstore verification).
# - -ldflags="-s -w": strip the symbol and DWARF tables to shrink the image
#   by ~30%. Debug? Use a separate build that omits these flags.
# - -buildvcs=false: skip baking the local git hash into the binary; CI
#   injects a versioned tag via the image tag instead.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux \
    go build \
      -trimpath \
      -ldflags="-s -w" \
      -buildvcs=false \
      -o /out/bias-firewall-api \
      ./cmd/server

# ---- runtime stage ------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

# Copy the static binary into a predictable PATH-resolvable location.
COPY --from=build /out/bias-firewall-api /usr/local/bin/bias-firewall-api

# Distroless images already set USER nonroot:nonroot; documented here for clarity.
USER nonroot:nonroot

EXPOSE 8080

# Use exec form so signals (SIGTERM from k8s on shutdown) reach the Go
# process directly instead of being swallowed by a shell.
ENTRYPOINT ["/usr/local/bin/bias-firewall-api"]
