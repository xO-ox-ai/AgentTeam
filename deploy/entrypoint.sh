#!/bin/sh
set -eu
umask 077
case "${1:-}" in browser-trust) shift; exec /usr/local/bin/agentteam-browser-trust "$@" ;; ca-fingerprint) exec sha256sum /data/caddy/pki/authorities/local/root.crt ;; -h|--help) exec agentteam "$@" ;; esac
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
case "${AGENTTEAM_BUILTIN_HTTPS:-false}" in
 true|false) ;;
 *) echo 'AGENTTEAM_BUILTIN_HTTPS must be true or false / 内建 HTTPS 开关必须为 true 或 false' >&2; exit 2 ;;
esac
if [ "${AGENTTEAM_BUILTIN_HTTPS:-false}" = true ]; then
 AGENTTEAM_HTTPS_HOST=${AGENTTEAM_HTTPS_HOST:-${AGENTTEAM_ENDPOINT:-}}
 if [ -z "$AGENTTEAM_HTTPS_HOST" ]; then echo 'Set AGENTTEAM_HTTPS_HOST to the Docker host LAN IP / 请设置 Docker 宿主机的内网 IP' >&2; exit 2; fi
 export AGENTTEAM_HTTPS_HOST
 case "$AGENTTEAM_HTTPS_HOST" in
  *[!a-zA-Z0-9.:_-]*) echo 'Invalid HTTPS host / HTTPS 主机名无效' >&2; exit 2 ;;
  *:*) AGENTTEAM_TLS_SITE="[$AGENTTEAM_HTTPS_HOST]" ;;
  *) AGENTTEAM_TLS_SITE="$AGENTTEAM_HTTPS_HOST" ;;
 esac
 export AGENTTEAM_TLS_SITE XDG_DATA_HOME=/data XDG_CONFIG_HOME=/data/caddy-config
 set -- "$@" -listen 127.0.0.1:8080 -origin "https://$AGENTTEAM_TLS_SITE:8443"
 caddy run --config /etc/agentteam/Caddyfile --adapter caddyfile &
 proxy=$!
 attempts=0
 while [ ! -s /data/caddy/pki/authorities/local/root.crt ]; do
  kill -0 "$proxy" || exit 1
  attempts=$((attempts+1))
  [ "$attempts" -lt 60 ] || exit 1
  sleep 1
 done
 export AGENTTEAM_PAIRING_CA=/data/caddy/pki/authorities/local/root.crt
 echo "Open / 打开 https://$AGENTTEAM_TLS_SITE:8443"
 echo 'First browser / 首次打开网页：docker exec agentteam agentteam-entrypoint browser-trust windows (or macos/linux)'
elif [ -n "${AGENTTEAM_ENDPOINT:-}" ]; then
 case "$AGENTTEAM_ENDPOINT" in
  http://*|https://*) set -- "$@" -origin "$AGENTTEAM_ENDPOINT" ;;
  *) echo 'For a LAN IP set AGENTTEAM_BUILTIN_HTTPS=true / 内网 IP 自动签发请启用 AGENTTEAM_BUILTIN_HTTPS=true' >&2; exit 2 ;;
 esac
fi
agentteam "$@" &
app=$!
if [ -n "$proxy" ]; then wait -n; exit 1; fi
wait "$app"
