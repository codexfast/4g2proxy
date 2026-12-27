#!/data/data/com.termux/files/usr/bin/sh
# Inicia o agente 4g2proxy no Termux.
# Uso: ./termux-start.sh HOST:PORTA NOME TOKEN [opcoes extras...]
# Ex.:  ./termux-start.sh vps.exemplo.com:7443 phone1 TOKEN --tls --insecure --user u --pass p

if [ "$#" -lt 3 ]; then
  echo "uso: $0 HOST:PORTA NOME TOKEN [opcoes extras...]"
  exit 2
fi

DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$DIR/4g2proxy-agent-android-arm64"
if [ ! -f "$BIN" ]; then
  BIN="$DIR/4g2proxy-agent-android-arm"
fi

termux-wake-lock 2>/dev/null || true

SERVER="$1"; NAME="$2"; TOKEN="$3"
shift 3

exec "$BIN" --server "$SERVER" --name "$NAME" --token "$TOKEN" --listen 127.0.0.1:1080 "$@"
