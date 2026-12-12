#!/bin/sh
set -eu
umask 077
case "${1:-}" in -h|--help) exec agentteam "$@" ;; esac
mkdir -p /data/redis
redis-server --bind 127.0.0.1 --port 6379 --protected-mode yes --dir /data/redis --dbfilename dump.rdb --save '60 1' --appendonly no --maxmemory 128mb --maxmemory-policy allkeys-lru &
cache=$!
app=
shutdown() {
 trap - EXIT INT TERM
 if [ -n "$app" ]; then kill -TERM "$app" 2>/dev/null || :; wait "$app" || :; fi
 kill -TERM "$cache" 2>/dev/null || :
 wait "$cache" || :
}
trap shutdown EXIT
trap 'exit 0' INT TERM
agentteam "$@" &
app=$!
wait "$app"
