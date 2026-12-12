#!/bin/sh
set -eu
umask 077
case "${1:-}" in ca-fingerprint) exec sha256sum /data/caddy/pki/authorities/local/root.crt ;; -h|--help) exec agentteam "$@" ;; esac
mkdir -p /data/redis
redis-server --bind 127.0.0.1 --port 6379 --protected-mode yes --dir /data/redis --dbfilename dump.rdb --save '60 1' --appendonly no --maxmemory 128mb --maxmemory-policy allkeys-lru &
cache=$!
app=
proxy=
shutdown() {
 trap - EXIT INT TERM
 if [ -n "$proxy" ]; then kill -TERM "$proxy" 2>/dev/null || :; wait "$proxy" || :; fi
 if [ -n "$app" ]; then kill -TERM "$app" 2>/dev/null || :; wait "$app" || :; fi
 kill -TERM "$cache" 2>/dev/null || :
 wait "$cache" || :
}
trap shutdown EXIT
trap 'exit 0' INT TERM
AGENTTEAM_HTTPS_HOST=
case "${AGENTTEAM_ENDPOINT:-}" in
 "") ;;
 http://*|https://*) set -- "$@" -origin "$AGENTTEAM_ENDPOINT" ;;
 *) AGENTTEAM_HTTPS_HOST=$AGENTTEAM_ENDPOINT; export AGENTTEAM_HTTPS_HOST ;;
esac
if [ -n "${AGENTTEAM_HTTPS_HOST:-}" ]; then
 case "$AGENTTEAM_HTTPS_HOST" in
  *[!a-zA-Z0-9.:_-]*) echo 'Invalid HTTPS host / HTTPS 主机名无效' >&2; exit 2 ;;
  *:*) AGENTTEAM_TLS_SITE="[$AGENTTEAM_HTTPS_HOST]" ;;
  *) AGENTTEAM_TLS_SITE="$AGENTTEAM_HTTPS_HOST" ;;
 esac
 export AGENTTEAM_TLS_SITE XDG_DATA_HOME=/data XDG_CONFIG_HOME=/data/caddy-config
 set -- "$@" -listen 127.0.0.1:8080 -origin "https://$AGENTTEAM_TLS_SITE:8443"
 caddy run --config /etc/agentteam/Caddyfile --adapter caddyfile &
 proxy=$!
fi
agentteam "$@" &
app=$!
if [ -n "$proxy" ]; then wait -n; exit 1; fi
wait "$app"
