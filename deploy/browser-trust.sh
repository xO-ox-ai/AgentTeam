#!/bin/sh
set -eu
root=/data/caddy/pki/authorities/local/root.crt
if [ "${AGENTTEAM_BUILTIN_HTTPS:-false}" != true ] || [ ! -s "$root" ]; then
 echo 'Built-in HTTPS is off or not ready / 内建 HTTPS 未开启或尚未就绪' >&2
 exit 1
fi
digest=$(sha256sum "$root")
digest=${digest%% *}
case "${1:-}" in
 windows)
  cert=$(base64 -w 0 "$root")
  cat <<EOF
# Trust this AgentTeam CA for the current Windows user / 为当前 Windows 用户信任此 AgentTeam 根证书
& {
  \$file = Join-Path ([IO.Path]::GetTempPath()) ('agentteam-' + [guid]::NewGuid() + '.crt')
  try {
    [IO.File]::WriteAllBytes(\$file,[Convert]::FromBase64String('$cert'))
    if ((Get-FileHash -LiteralPath \$file).Hash -ne '$digest') { throw 'Certificate checksum mismatch / 证书校验失败' }
    Import-Certificate -FilePath \$file -CertStoreLocation Cert:\CurrentUser\Root -ErrorAction Stop | Out-Null
  } finally { Remove-Item -LiteralPath \$file -ErrorAction SilentlyContinue }
}
EOF
  ;;
 macos|linux)
  echo '('
  echo 'set -eu'
  echo 'file=$(mktemp)'
  echo 'trap '\''rm -f "$file"'\'' EXIT'
  echo "cat > \"\$file\" <<'AGENTTEAM_ROOT'"
  cat "$root"
  echo 'AGENTTEAM_ROOT'
  if [ "$1" = macos ]; then
   printf 'printf "%%s  %%s\\n" %s "$file" | shasum -a 256 -c -\n' "$digest"
   echo 'security add-trusted-cert -r trustRoot -k "$HOME/Library/Keychains/login.keychain-db" "$file"'
  else
   printf 'printf "%%s  %%s\\n" %s "$file" | sha256sum -c -\n' "$digest"
   printf '%s\n' "if command -v update-ca-certificates >/dev/null; then sudo install -m 644 \"\$file\" /usr/local/share/ca-certificates/agentteam-$digest.crt && sudo update-ca-certificates; elif command -v update-ca-trust >/dev/null; then sudo install -m 644 \"\$file\" /etc/pki/ca-trust/source/anchors/agentteam-$digest.crt && sudo update-ca-trust; else echo 'Import the exported CA in your browser / 请在浏览器中导入根证书' >&2; exit 1; fi"
  fi
  echo ')'
  ;;
 *) echo 'Usage / 用法: agentteam-entrypoint browser-trust windows|macos|linux' >&2; exit 2 ;;
esac
