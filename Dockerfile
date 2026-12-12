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

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && addgroup -g 10001 agentteam && adduser -D -H -u 10001 -G agentteam agentteam && mkdir -m 0700 /data && chown agentteam:agentteam /data
LABEL org.opencontainers.image.source="https://github.com/xO-ox-ai/AgentTeam" org.opencontainers.image.licenses="MIT" org.opencontainers.image.version="0.1.0"
COPY LICENSE THIRD_PARTY_NOTICES.txt /usr/share/licenses/agentteam/
COPY --from=build /agentteam /usr/local/bin/agentteam
USER 10001:10001
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["agentteam"]
CMD ["-listen", "0.0.0.0:8080", "-origin", "http://127.0.0.1:8080", "-data", "/data"]
