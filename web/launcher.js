import { tr } from "./i18n.js";
export function posixDiscovery() {
  return `
  agentteam_probe_dir=$(mktemp -d "\${TMPDIR:-/tmp}/agentteam-probe.XXXXXXXX") || return 1
  agentteam_finish() {
    agentteam_rc=$?
    if [ -n "$agentteam_lock" ]; then rmdir "$agentteam_lock" 2>/dev/null || :; fi
    rm -f "$agentteam_probe_dir/result"
    rmdir "$agentteam_probe_dir" 2>/dev/null || :
    if [ "$agentteam_rc" -ne 0 ]; then agentteam_report bind_shell_failed; fi
    return "$agentteam_rc"
  }
  agentteam_lock=''
  trap agentteam_finish 0
  agentteam_probe() {
    "$@" > "$agentteam_probe_dir/result" 2>&1 &
    agentteam_probe_pid=$!
    (sleep 10; kill -KILL "$agentteam_probe_pid" 2>/dev/null) </dev/null >/dev/null 2>&1 &
    agentteam_watchdog=$!
    wait "$agentteam_probe_pid" 2>/dev/null
    agentteam_probe_status=$?
    kill "$agentteam_watchdog" 2>/dev/null || true
    wait "$agentteam_watchdog" 2>/dev/null || true
    agentteam_output=$(cat "$agentteam_probe_dir/result")
    return "$agentteam_probe_status"
  }
  agentteam_candidate() {
    [ -f "$1" ] || return 1
    agentteam_failure="$1：${tr("launcher.8596fa0b30")}"
    [ -x "$1" ] || return 1
    agentteam_dir=$(cd -- "$(dirname -- "$1")" && pwd -P) || return 1
    agentteam_codex="$agentteam_dir/$(basename -- "$1")"
    agentteam_failure="$1：${tr("launcher.77600c2b3e")}"
    agentteam_probe "$agentteam_codex" --version || return 1
    case "$agentteam_output" in codex-cli\\ [0-9]*.[0-9]*.[0-9]*) ;; *) agentteam_failure="$1：${tr("launcher.9dadef451c")} Codex CLI"; return 1;; esac
    agentteam_version=$agentteam_output
    agentteam_failure="$1：${tr("launcher.ef0861dc95")} Codex"
    agentteam_probe "$agentteam_codex" exec-server --help || return 1
    case "$agentteam_output" in *--remote*) ;; *) return 1;; esac
    case "$agentteam_output" in *--environment-id*) ;; *) return 1;; esac
    case "$agentteam_output" in *--registration-bearer-stdin*) ;; *) return 1;; esac
    agentteam_failure="$1：${tr("launcher.2000ac585d")} app-server proxy，${tr("launcher.bd0cffd50b")} Codex"
    agentteam_probe "$agentteam_codex" app-server --help || return 1
    case "$agentteam_output" in *--listen*) ;; *) return 1;; esac
    case "$agentteam_output" in *proxy*) ;; *) return 1;; esac
    return 0
  }
  agentteam_directory() {
    for agentteam_relative in codex bin/codex Contents/Resources/codex resources/codex; do
      agentteam_candidate "$1/$agentteam_relative" && return 0
    done
    return 1
  }
  agentteam_find_codex() {
    agentteam_failure='${tr("launcher.b1725ee3f0")} Codex，${tr("launcher.7842c4ab98")}'
    if [ -n "$agentteam_requested" ]; then
      if [ -d "$agentteam_requested" ]; then agentteam_directory "$agentteam_requested" && return 0
      else agentteam_candidate "$agentteam_requested" && return 0; fi
      printf '${tr("launcher.0cf5981662")}%s\\n' "$agentteam_failure" >&2
      return 1
    fi
    agentteam_candidate ./codex && return 0
    case "$(uname -s)" in
      Darwin)
        for agentteam_install in /Applications/Codex.app "$HOME/Applications/Codex.app"; do
          agentteam_directory "$agentteam_install" && return 0
        done;;
      Linux)
        for agentteam_install in /opt/Codex /opt/codex /usr/lib/codex /usr/share/codex "$HOME/.local/share/codex"; do
          agentteam_directory "$agentteam_install" && return 0
        done;;
    esac
    agentteam_search_path="\${PATH-}:"
    while [ -n "$agentteam_search_path" ]; do
      agentteam_path_entry=\${agentteam_search_path%%:*}
      agentteam_search_path=\${agentteam_search_path#*:}
      agentteam_candidate "\${agentteam_path_entry:-.}/codex" && return 0
    done
    for agentteam_install in "$HOME/.local/bin" "$HOME/bin" /opt/homebrew/bin /usr/local/bin /usr/bin /snap/bin; do
      agentteam_candidate "$agentteam_install/codex" && return 0
    done
    printf '${tr("launcher.c70e1e20d4")}%s\\n' "$agentteam_failure" >&2
    return 1
  }
  agentteam_find_codex || return 1
`;
}

export function posixBackground(data) {
  const q=value=>`'${String(value).replaceAll("'","'\\''")}'`;
  const worker=String.raw`
umask 077
directory=$1; codex=$2; server=$3; device=$4
IFS= read -r token || exit 1
log="$directory/executor.log"
printf '%s\n' "$$" > "$directory/worker.pid"
ps -p $$ -o lstart= > "$directory/worker.started"
executor_pid=''
logger_pid=''
fifo="$directory/output.$$"
cleanup() {
  test -z "$executor_pid" || kill "$executor_pid" 2>/dev/null || true
  test -z "$logger_pid" || kill "$logger_pid" 2>/dev/null || true
  rm -f "$fifo"
}
trap 'exit 143' TERM INT
trap cleanup EXIT
mkfifo "$fifo" || exit 1
while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in *"$token"*) line='[REDACTED executor output]';; esac
  if [ -f "$log" ] && [ "$(wc -c < "$log")" -gt 5242880 ]; then mv -f "$log" "$log.1"; fi
  printf '%s %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$line" >> "$log"
done < "$fifo" &
logger_pid=$!
${data.pairing_ca ? 'export SSL_CERT_FILE="$AGENTTEAM_CA_FILE"' : ""}
printf '%s\n' "$token" | "$codex" exec-server --remote "$server" --environment-id "$device" --registration-bearer-stdin > "$fifo" 2>&1 &
executor_pid=$!
printf '%s\n' "$executor_pid" > "$directory/executor.pid"
ps -p "$executor_pid" -o lstart= > "$directory/executor.started"
wait "$executor_pid"
code=$?
wait "$logger_pid" || true
logger_pid=''; executor_pid=''
printf '%s exec-server exited; code=%s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$code" >> "$log"
exit "$code"
`;
  return String.raw`
  agentteam_server=${q(data.server_url)}
  agentteam_device=${q(data.device_id)}
  agentteam_hash=$(printf '%s' "$agentteam_server" | cksum | cut -d ' ' -f 1)
  agentteam_state_root=$(printenv XDG_STATE_HOME 2>/dev/null || true)
  [ -n "$agentteam_state_root" ] || agentteam_state_root="$HOME/.local/state"
  agentteam_state="$agentteam_state_root/agentteam/exec-server/$agentteam_hash/$agentteam_device"
  mkdir -p "$agentteam_state" || return 1
  chmod 700 "$agentteam_state"
  if ! mkdir "$agentteam_state/launch.lock" 2>/dev/null; then echo '${tr("launcher.745c939f64")}' >&2; return 1; fi
  agentteam_lock="$agentteam_state/launch.lock"
  # Stop only matching executors; neither the desktop client nor other devices match.
  ps -eo pid=,args= | while read -r agentteam_pid agentteam_command; do
    case "$agentteam_command " in *" exec-server --remote $agentteam_server --environment-id $agentteam_device "*)
      case "$(ps -p "$agentteam_pid" -o comm= 2>/dev/null)" in *codex*) kill "$agentteam_pid" 2>/dev/null || true;; esac;;
    esac
  done
  if [ -f "$agentteam_state/worker.pid" ] && [ -f "$agentteam_state/worker.started" ]; then
    agentteam_old=$(cat "$agentteam_state/worker.pid")
    case "$agentteam_old" in ''|*[!0-9]*) ;; *)
      agentteam_started=$(cat "$agentteam_state/worker.started")
      if [ "$agentteam_old" -gt 1 ] && [ -n "$agentteam_started" ] && [ "$(ps -p "$agentteam_old" -o lstart= 2>/dev/null)" = "$agentteam_started" ]; then
        case "$(ps -p "$agentteam_old" -o args= 2>/dev/null)" in *"agentteam-worker $agentteam_state "*) kill "$agentteam_old" 2>/dev/null || true;; esac
      fi;;
    esac
  fi
  rm -f "$agentteam_state/executor.pid" "$agentteam_state/executor.started"
  set -- sh
  if [ "$(uname -s)" = Linux ] && command -v setsid >/dev/null 2>&1; then
    set -- setsid sh
  fi
  printf '%s\n' ${q(data.device_token)} | nohup "$@" -c ${q(worker)} agentteam-worker "$agentteam_state" "$agentteam_codex" "$agentteam_server" "$agentteam_device" >/dev/null 2>&1 &
  agentteam_worker=$!
  agentteam_ready=0
  for agentteam_try in 1 2 3 4 5 6 7 8 9 10; do
    if [ -f "$agentteam_state/executor.pid" ]; then agentteam_ready=1; break; fi
    sleep 1
  done
  rmdir "$agentteam_state/launch.lock" && agentteam_lock=''
  if [ "$agentteam_ready" -ne 1 ] || ! kill -0 "$(cat "$agentteam_state/executor.pid")" 2>/dev/null; then echo "${tr("launcher.28e5598065")} $agentteam_state/executor.log" >&2; return 1; fi
  printf '${tr("launcher.620a983484")}PID: %s\n${tr("launcher.2707bfd203")}: %s/executor.log\n${tr("launcher.3893060de8")}\n' "$(cat "$agentteam_state/executor.pid")" "$agentteam_state"
`;
}
