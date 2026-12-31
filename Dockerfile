# home-tools: one image with the server (UI built in) and the importer.
#   docker build -t home-tools .
# Data is never in the image: mount a host folder at /data (deploy/).

# Build stages run on the builder's own platform and cross-compile (the UI
# is platform-independent, Go cross-compiles natively), so multi-arch
# builds need no emulation.

# 1. Web UI
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
# Same pnpm as "packageManager" in web/package.json (keep them in sync).
RUN npm install -g pnpm@10.28.0
WORKDIR /src/web
# Manifests first, so dependencies are cached until they change.
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
COPY web/packages/ui/package.json packages/ui/
COPY web/apps/fitness/package.json apps/fitness/
COPY web/apps/games/package.json apps/games/
COPY web/apps/discord/package.json apps/discord/
COPY web/apps/tools/package.json apps/tools/
COPY web/apps/chat/package.json apps/chat/
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# Optional local release checks. BuildKit skips these targets for the
# runtime image. Keep the race detector on the builder's native architecture.
FROM web AS webcheck
RUN pnpm check && touch /web-ok

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS checks
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN make check
COPY --from=webcheck /web-ok /web-ok
ARG SCAN_DATE
RUN echo "Checking advisories for $SCAN_DATE" && go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

# 2. Go binaries (static, so the runtime image needs no libc)
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
COPY --from=web /src/web/apps/fitness/dist web/apps/fitness/dist
COPY --from=web /src/web/apps/games/dist web/apps/games/dist
COPY --from=web /src/web/apps/discord/dist web/apps/discord/dist
COPY --from=web /src/web/apps/tools/dist web/apps/tools/dist
COPY --from=web /src/web/apps/chat/dist web/apps/chat/dist
# VERSION (the commit, from CI) shows in the log and /healthz.
ARG VERSION=dev
RUN go build -tags webembed -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/home-tools ./cmd/home-tools \
 && go build -trimpath -ldflags="-s -w" -o /out/fitness-import ./cmd/fitness-import

# 3. Runtime: no shell, no package manager; CA certs for the importer
#    and the Discord bot (HTTPS + websocket to Discord).
FROM gcr.io/distroless/static-debian12
COPY --from=go /out/ /usr/local/bin/
EXPOSE 8080
ENTRYPOINT ["home-tools", "-addr", ":8080", "-data", "/data"]
