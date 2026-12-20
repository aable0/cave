# syntax=docker/dockerfile:1

# Cave: one static binary with the web UI embedded, in an empty image.
#
# Both build stages run on the build machine's own architecture
# ($BUILDPLATFORM): Vite output is plain files and Go cross-compiles, so an
# image for another platform (e.g. linux/arm64 from an x86 machine) needs no
# emulation. The final stage only copies files (no RUN), so it needs none
# either.
#
#   docker build -t cave:latest .
#   make image PLATFORM=linux/arm64

# ---- Frontend: static files in /src/frontend/dist -------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# ---- Server: one static binary with the frontend embedded ------------------
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY frontend/embed.go frontend/
COPY --from=web /src/frontend/dist/ frontend/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/cave ./cmd/server
# An empty /data for the final stage to copy, since it cannot mkdir.
RUN mkdir /out/data

# ---- Runtime: the binary and nothing else ----------------------------------
FROM scratch
COPY --from=build /out/cave /cave
# Owned by the runtime user so the server can create its files when no
# volume is mounted. With the usual bind mount, the host directory's owner
# applies instead (CAVE_UID/CAVE_GID in docker-compose.yml).
COPY --from=build --chown=1000:1000 /out/data /data
ENV PORT=8080 \
    DATA_DIR=/data
EXPOSE 8080
USER 1000:1000
# There is no shell or curl in the image: the binary probes itself.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/cave", "healthcheck"]
ENTRYPOINT ["/cave"]
