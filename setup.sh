#!/usr/bin/env bash
# Generates the server config and everything a client needs, then prints the link.
# install.sh calls this for you; run it directly for proxy mode or a custom setup.
#
#   ./setup.sh vpn.example.com                   tls: bundled Caddy terminates TLS on 443
#   ./setup.sh --mode reality vpn.example.com    reality: Xray owns 443, bundled Caddy is the target
#   ./setup.sh --mode proxy vpn.example.com      proxy: Xray only, behind your existing reverse proxy
#   ./setup.sh --force ...                       regenerate all keys (old links stop working)
#
# Environment: OUTBOUND_IP=<second IPv4> BLOCK_RU=0 GUARD=0|1 XRAY_IMAGE=... GUARD_IMAGE=...
#              proxy mode: PROXY_NETWORK=web PROXY_UPSTREAM=tunnelvision XRAY_PORT=<port>
#
# Output: xray/config.json (server), .env (compose), allow.txt (guard), and in client/:
#         link.txt (vless:// URI for apps), client.json (Xray CLI config), caddy.txt (proxy mode).
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")"

die() { echo "setup: $*" >&2; exit 1; }
usage() { sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

FORCE=0 MODE=tls DOMAIN=''
while [[ $# -gt 0 ]]; do
  case "$1" in
    --force) FORCE=1; shift ;;
    --mode) [[ $# -ge 2 ]] || die '--mode needs tls, reality or proxy'; MODE=$2; shift 2 ;;
    -h|--help) usage ;;
    -*) die "unknown option: $1" ;;
    *) DOMAIN=$1; shift ;;
  esac
done
[[ "$MODE" =~ ^(tls|reality|proxy)$ ]] || die "mode must be tls, reality or proxy, got: $MODE"
DOMAIN=$(printf '%s' "$DOMAIN" | tr '[:upper:]' '[:lower:]' | sed 's/\.$//')
[[ "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]] || usage 1
OUTBOUND_IP=${OUTBOUND_IP:-}
BLOCK_RU=${BLOCK_RU:-1}
PROXY_NETWORK=${PROXY_NETWORK:-web}
PROXY_UPSTREAM=${PROXY_UPSTREAM:-tunnelvision}
# The guard filters every service on ports 80/443 of the host, so a shared proxy host opts in explicitly.
if [[ "$MODE" == proxy ]]; then GUARD=${GUARD:-0}; else GUARD=${GUARD:-1}; fi
if [[ -e xray/config.json && $FORCE == 0 ]]; then
  die 'xray/config.json already exists; use --force to regenerate (old links stop working)'
fi

hex() { od -An -tx1 -N"$1" /dev/urandom | tr -d ' \n'; }
enc() { local s=$1 o='' c i; for ((i = 0; i < ${#s}; i++)); do c=${s:i:1}
  case "$c" in [a-zA-Z0-9.~_-]) o+=$c ;; *) o+=$(printf '%%%02X' "'$c") ;; esac; done; printf '%s' "$o"; }

[[ "$MODE" != proxy ]] || export COMPOSE_FILE=compose.proxy.yaml
mkdir -p xray client && chmod 755 xray   # xray/ must be readable by the container user
IMAGE=$(docker compose config --images xray)
# Prefer a local image, then the published one, then build from the Dockerfile.
docker image inspect "$IMAGE" >/dev/null 2>&1 || docker compose pull -q xray 2>/dev/null || docker compose build -q xray
xray() { docker run --rm -i -v "$PWD/xray:/etc/xray:ro" "$IMAGE" "$@"; }

UUID=$(xray uuid | tr -d '\r\n')
KEYS=$(xray vlessenc)
# First pair = X25519 authentication (short link, fits a QR code).
DECRYPTION=$(printf '%s\n' "$KEYS" | sed -nE 's/.*"decryption": *"([^"]+)".*/\1/p' | head -n1)
ENCRYPTION=$(printf '%s\n' "$KEYS" | sed -nE 's/.*"encryption": *"([^"]+)".*/\1/p' | head -n1)
[[ -n "$UUID" && -n "$DECRYPTION" && -n "$ENCRYPTION" ]] || die 'failed to generate VLESS keys'
XHTTP_PATH="/$(hex 16)/"
RANDOM_PORT=$((20000 + 0x$(hex 2) % 40000))

case "$MODE" in
  reality)
    X25519=$(xray x25519)
    REALITY_PRIVATE=$(printf '%s\n' "$X25519" | sed -nE 's/^Private ?Key: *//p' | head -n1)
    REALITY_PUBLIC=$(printf '%s\n' "$X25519" | sed -nE 's/^(Public ?Key|Password( \(PublicKey\))?): *//p' | head -n1)
    [[ -n "$REALITY_PRIVATE" && -n "$REALITY_PUBLIC" ]] || die 'failed to generate Reality keys'
    SHORT_ID=$(hex 8)
    LISTEN=0.0.0.0 PORT=443 XHTTP_MODE=auto XRAY_USER=0:0 SECURITY=reality
    SERVER_SECURITY='"security": "reality",
      "realitySettings": {
        "target": "127.0.0.1:8443",
        "xver": 1,
        "serverNames": ["'"$DOMAIN"'"],
        "privateKey": "'"$REALITY_PRIVATE"'",
        "shortIds": ["'"$SHORT_ID"'"]
      },'
    CLIENT_SECURITY='"security": "reality",
      "realitySettings": { "serverName": "'"$DOMAIN"'", "fingerprint": "firefox",
        "publicKey": "'"$REALITY_PUBLIC"'", "shortId": "'"$SHORT_ID"'", "spiderX": "/" },'
    ;;
  tls|proxy)
    # tls: bundled Caddy on the host network reaches 127.0.0.1; proxy: the proxy reaches the container.
    if [[ "$MODE" == tls ]]; then LISTEN=127.0.0.1; else LISTEN=0.0.0.0; fi
    PORT=${XRAY_PORT:-$RANDOM_PORT} XHTTP_MODE=packet-up XRAY_USER=65532:65532 SECURITY=tls
    SERVER_SECURITY='"security": "none",'
    CLIENT_SECURITY='"security": "tls",
      "tlsSettings": { "serverName": "'"$DOMAIN"'", "fingerprint": "firefox", "alpn": ["h2", "http/1.1"] },'
    ;;
esac
[[ "$PORT" =~ ^[0-9]+$ ]] || die "invalid XRAY_PORT: $PORT"

SEND_THROUGH=''
[[ -z "$OUTBOUND_IP" ]] || SEND_THROUGH="\"sendThrough\": \"$OUTBOUND_IP\","
RU_RULES=''
if [[ "$BLOCK_RU" == 1 ]]; then
  RU_RULES='{ "type": "field", "domain": ["domain:ru", "domain:su", "domain:xn--p1ai"], "outboundTag": "block" },
      { "type": "field", "ip": ["geoip:ru"], "outboundTag": "block" },'
fi

cat > xray/config.json <<EOF
{
  "log": { "loglevel": "warning", "access": "none" },
  "inbounds": [{
    "listen": "$LISTEN",
    "port": $PORT,
    "protocol": "vless",
    "settings": {
      "clients": [{ "id": "$UUID", "flow": "xtls-rprx-vision", "email": "user1" }],
      "decryption": "$DECRYPTION"
    },
    "streamSettings": {
      "network": "xhttp",
      $SERVER_SECURITY
      "xhttpSettings": { "path": "$XHTTP_PATH", "mode": "$XHTTP_MODE" }
    },
    "sniffing": { "enabled": true, "destOverride": ["http", "tls"], "routeOnly": true }
  }],
  "outbounds": [
    { "tag": "direct", "protocol": "freedom", $SEND_THROUGH
      "streamSettings": { "sockopt": { "domainStrategy": "UseIPv4" } } },
    { "tag": "block", "protocol": "blackhole" }
  ],
  "routing": {
    "domainStrategy": "IPOnDemand",
    "rules": [
      $RU_RULES
      { "type": "field", "ip": ["geoip:private"], "outboundTag": "block" }
    ]
  }
}
EOF
chmod 644 xray/config.json   # the container user must be able to read it

{
  echo "DOMAIN=$DOMAIN"
  echo "MODE=$MODE"
  echo "XHTTP_PATH=$XHTTP_PATH"
  echo "XRAY_PORT=$PORT"
  echo "XRAY_USER=$XRAY_USER"
  [[ "$GUARD" != 1 ]] || echo "COMPOSE_PROFILES=guard"
  if [[ "$MODE" == proxy ]]; then
    echo "COMPOSE_FILE=compose.proxy.yaml"
    echo "PROXY_NETWORK=$PROXY_NETWORK"
    echo "PROXY_UPSTREAM=$PROXY_UPSTREAM"
  fi
  [[ -z "${XRAY_IMAGE:-}" ]] || echo "XRAY_IMAGE=$XRAY_IMAGE"
  [[ -z "${GUARD_IMAGE:-}" ]] || echo "GUARD_IMAGE=$GUARD_IMAGE"
} > .env

if [[ ! -e allow.txt ]]; then
  {
    echo '# Networks that the guard never blocks, one IP or CIDR per line.'
    ssh_ip=${SSH_CONNECTION:-}
    ssh_ip=${ssh_ip%% *}
    [[ -z "$ssh_ip" ]] || echo "$ssh_ip  # SSH client during setup"
  } > allow.txt
fi
chmod 644 allow.txt

xray run -test -c /etc/xray/config.json >/dev/null

# --- client files -------------------------------------------------------------------------
NAME="tunnelvision-$DOMAIN"
LINK="vless://$UUID@$DOMAIN:443?encryption=$(enc "$ENCRYPTION")&flow=xtls-rprx-vision&type=xhttp"
LINK+="&path=$(enc "$XHTTP_PATH")&mode=$XHTTP_MODE&security=$SECURITY&sni=$DOMAIN&fp=firefox"
if [[ "$MODE" == reality ]]; then
  LINK+="&pbk=$REALITY_PUBLIC&sid=$SHORT_ID&spx=$(enc /)"
else
  LINK+="&alpn=$(enc h2,http/1.1)&host=$DOMAIN"
fi
LINK+="#$(enc "$NAME")"
printf '%s\n' "$LINK" > client/link.txt

HOST_HEADER=''
[[ "$MODE" == reality ]] || HOST_HEADER=", \"host\": \"$DOMAIN\""
# Desktop/CLI client: SOCKS5 on 127.0.0.1:10808, HTTP on 127.0.0.1:10809. Private and Russian
# destinations go direct (the server refuses Russian destinations when BLOCK_RU=1).
cat > client/client.json <<EOF
{
  "log": { "loglevel": "warning" },
  "inbounds": [
    { "tag": "socks", "listen": "127.0.0.1", "port": 10808, "protocol": "socks", "settings": { "udp": true } },
    { "tag": "http", "listen": "127.0.0.1", "port": 10809, "protocol": "http" }
  ],
  "outbounds": [
    {
      "tag": "proxy",
      "protocol": "vless",
      "settings": { "vnext": [{ "address": "$DOMAIN", "port": 443,
        "users": [{ "id": "$UUID", "encryption": "$ENCRYPTION", "flow": "xtls-rprx-vision" }] }] },
      "streamSettings": {
        "network": "xhttp",
        $CLIENT_SECURITY
        "xhttpSettings": { "path": "$XHTTP_PATH", "mode": "$XHTTP_MODE"$HOST_HEADER }
      }
    },
    { "tag": "direct", "protocol": "freedom" }
  ],
  "routing": {
    "domainStrategy": "IPIfNonMatch",
    "rules": [
      { "type": "field", "domain": ["domain:ru", "domain:su", "domain:xn--p1ai"], "outboundTag": "direct" },
      { "type": "field", "ip": ["geoip:private", "geoip:ru"], "outboundTag": "direct" }
    ]
  }
}
EOF
xray run -test -c stdin: < client/client.json >/dev/null || die 'generated client.json is invalid'

if [[ "$MODE" == proxy ]]; then
  cat > client/caddy.txt <<EOF
# Add to the site block of $DOMAIN in your Caddyfile, then reload Caddy.
# Only the secret path reaches Xray; everything else keeps going to the existing handlers.
@tunnelvision path ${XHTTP_PATH}*
handle @tunnelvision {
	reverse_proxy h2c://$PROXY_UPSTREAM:$PORT {
		flush_interval -1
		header_up -X-Forwarded-For
	}
}
EOF
fi
chmod 700 client; chmod 600 client/*

echo "OK ($MODE mode). Client files: client/link.txt, client/client.json"
if [[ "$MODE" == proxy ]]; then
  echo "Caddy: add client/caddy.txt to the $DOMAIN site block; Xray joins the '$PROXY_NETWORK' network."
fi
echo "Start: docker compose up -d --force-recreate"
echo
echo "$LINK"
if command -v qrencode >/dev/null; then qrencode -t ANSIUTF8 -m 1 "$LINK"; fi
