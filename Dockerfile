FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w" -o /agentteam ./cmd/agentteam

RUN set -eu; for os in windows linux darwin; do for arch in amd64 arm64; do \
    ext=""; if [ "$os" = windows ]; then ext=".exe"; fi; \
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags="-s -w" \
    -o "/helpers/connect-$os-$arch$ext" ./cmd/connect-helper; done; done


FROM caddy:2-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 AS https
FROM redis:7.4.12-alpine
RUN apk add --no-cache ca-certificates tzdata && addgroup -g 10001 agentteam && adduser -D -H -u 10001 -G agentteam agentteam && mkdir -p /data && chmod 0700 /data && chown agentteam:agentteam /data
LABEL org.opencontainers.image.title="AgentTeam" \
      org.opencontainers.image.description="Self-hosted Codex collaboration on your computers. Share one thread across roles, inspect authorized connections and revise plans with evidence." \
      org.opencontainers.image.source="https://github.com/xO-ox-ai/AgentTeam" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="0.2.19"
COPY LICENSE THIRD_PARTY_NOTICES.txt /usr/share/licenses/agentteam/
COPY --from=build /agentteam /usr/local/bin/agentteam
COPY --from=build /helpers/ /opt/connect/
COPY --from=https /usr/bin/caddy /usr/local/bin/caddy
COPY deploy/Caddyfile /etc/agentteam/Caddyfile
USER 10001:10001
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080 8443
ENV AGENTTEAM_REDIS_ADDRESS=127.0.0.1:6379
COPY --chmod=755 deploy/entrypoint.sh /usr/local/bin/agentteam-entrypoint
COPY --chmod=755 deploy/browser-trust.sh /usr/local/bin/agentteam-browser-trust
ENTRYPOINT ["/usr/local/bin/agentteam-entrypoint"]
CMD ["-listen", "0.0.0.0:8080", "-origin", "http://127.0.0.1:8080", "-data", "/data"]
