#!/usr/bin/env bash
# Local end-to-end test without a VPS: real setup.sh output and Caddyfiles (plus
# `tls internal`), an Xray client built from link.txt, curl through its SOCKS port.
#   test/e2e.sh                 all modes (tls, reality, proxy)
#   test/e2e.sh reality         one mode
#   KEEP=1 test/e2e.sh tls      keep containers and the work directory
set -Eeuo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
export XRAY_IMAGE=${XRAY_IMAGE:-tunnelvision:e2e}
export GUARD_IMAGE=${GUARD_IMAGE:-tunnelvision-guard:e2e}
if [[ -z "${SKIP_BUILD:-}" ]]; then
  docker build -q -t "$XRAY_IMAGE" "$ROOT" >/dev/null
  docker build -q -t "$GUARD_IMAGE" "$ROOT/guard" >/dev/null
fi
docker pull -q curlimages/curl >/dev/null   # keep pull output out of the checks
MODES=("$@"); [[ ${#MODES[@]} -gt 0 ]] || MODES=(tls reality proxy)

FAILED=0
pass() { echo "PASS [$MODE] $1"; }
fail() { echo "FAIL [$MODE] $1"; FAILED=1; }
expect() { if [[ "$2" == "$3" ]]; then pass "$1 ($2)"; else fail "$1: got '$2', want '$3'"; fi; }
expect_not() { if [[ "$2" != "$3" ]]; then pass "$1 (${2:0:60})"; else fail "$1: got '$2'"; fi; }

run_mode() {
  MODE=$1
  local T P DC NET
  T=$(mktemp -d "/tmp/tunnelvision-e2e-$MODE.XXXXXX")
  P="tunnelvision-e2e-$MODE"
  DC=(docker compose -p "$P" -f "$T/compose.yaml")
  NET="${P}_net"
  if [[ -z "${KEEP:-}" ]]; then
    # shellcheck disable=SC2064  # expand now: the trap must clean up this mode's directory
    trap "docker compose -p '$P' -f '$T/compose.yaml' --profile guard down -v >/dev/null 2>&1 || true; rm -rf '$T'" RETURN
  fi
  echo "== $MODE (workdir $T)"

  mkdir -p "$T/src"
  cp -R "$ROOT/setup.sh" "$ROOT/Dockerfile" "$ROOT/compose.yaml" "$ROOT/compose.proxy.yaml" "$ROOT/caddy" "$ROOT/guard" "$T/src/"
  (cd "$T/src" && SSH_CONNECTION='' ./setup.sh --mode "$MODE" vpn.test >/dev/null)
  local XRAY_USER
  XRAY_USER=$(sed -n 's/^XRAY_USER=//p' "$T/src/.env")   # not sourced: that would fire the RETURN trap
  if [[ "$MODE" == proxy ]]; then
    # An existing Caddy that compresses everything in the block, like a typical shared site.
    { printf '{\n\tadmin off\n}\nvpn.test {\n\ttls internal\n\tencode zstd gzip\n'
      grep -v '^#' "$T/src/client/caddy.txt" | sed 's/^/\t/'
      printf '\thandle {\n\t\trespond "existing site" 404\n\t}\n}\n'; } > "$T/Caddyfile"
  else
    awk '{print} /^(https:\/\/)?\{\$DOMAIN\}(:8443)? \{$/ {print "\ttls internal"}' \
      "$T/src/caddy/$MODE.Caddyfile" > "$T/Caddyfile"
  fi
  grep -q 'tls internal' "$T/Caddyfile"

  python3 -I - "$(cat "$T/src/client/link.txt")" > "$T/client.json" <<'PY'
import json, sys
from urllib.parse import urlsplit, parse_qs
u = urlsplit(sys.argv[1]); q = {k: v[0] for k, v in parse_qs(u.query).items()}
stream = {"network": q["type"], "security": q["security"],
          "xhttpSettings": {"path": q["path"], "mode": q["mode"], **({"host": q["host"]} if "host" in q else {})}}
if q["security"] == "reality":
    stream["realitySettings"] = {"serverName": q["sni"], "fingerprint": q["fp"], "publicKey": q["pbk"],
                                 "shortId": q["sid"], "spiderX": q.get("spx", "/")}
else:  # test-only: trust Caddy's local CA
    stream["tlsSettings"] = {"serverName": q["sni"], "fingerprint": q["fp"], "alpn": q["alpn"].split(","),
        "certificates": [{"usage": "verify", "certificateFile": "/data/caddy/pki/authorities/local/root.crt"}]}
print(json.dumps({"log": {"loglevel": "warning"},
  "inbounds": [{"listen": "0.0.0.0", "port": 1080, "protocol": "socks", "settings": {"udp": False}}],
  "outbounds": [{"protocol": "vless", "streamSettings": stream, "settings": {"vnext": [{
    "address": u.hostname, "port": u.port,
    "users": [{"id": u.username, "encryption": q["encryption"], "flow": q["flow"]}]}]}}]}))
PY
  : > "$T/allow.txt"
  # The guard is root without CAP_DAC_OVERRIDE: it needs world-readable files, like on a server.
  chmod 755 "$T"
  chmod 644 "$T/client.json" "$T/Caddyfile" "$T/allow.txt"

  # tls/reality: Caddy shares Xray's network namespace (host networking on a VPS).
  # proxy: Xray and an independent Caddy on one Docker network (an existing reverse proxy).
  local CLIENT_IP=10.250.73.200 entry=xray xray_net="networks: { net: { aliases: [vpn.test] } }" caddy_net="network_mode: service:xray"
  if [[ "$MODE" == proxy ]]; then
    entry=caddy
    xray_net="networks: { net: { aliases: [tunnelvision] } }"
    caddy_net="networks: { net: { aliases: [vpn.test] } }"
  fi
  cat > "$T/compose.yaml" <<EOF
services:
  xray:
    image: $XRAY_IMAGE
    user: "$XRAY_USER"
    read_only: true
    cap_drop: [ALL]
    cap_add: [NET_BIND_SERVICE]
    environment: { GOMEMLIMIT: 96MiB }
    volumes: ["$T/src/xray/config.json:/etc/xray/config.json:ro"]
    $xray_net
  caddy:
    image: caddy:2.11.9-alpine
    $caddy_net
    env_file: ["$T/src/.env"]
    volumes: ["$T/Caddyfile:/etc/caddy/Caddyfile:ro", "pki:/data"]
  guard:
    image: $GUARD_IMAGE
    profiles: [guard]
    network_mode: service:$entry
    read_only: true
    tmpfs: [/tmp]
    cap_drop: [ALL]
    cap_add: [NET_ADMIN]
    environment: { GUARD_LIST: /test/list.txt, GUARD_LIST_URL: "", GUARD_MIN_ENTRIES: "1" }
    volumes: ["$T:/test:ro", "$T/allow.txt:/etc/tunnelvision/allow.txt:ro"]
  client:
    image: $XRAY_IMAGE
    user: "0"
    volumes: ["$T/client.json:/etc/xray/config.json:ro", "pki:/data:ro"]
    # Fixed address: Docker may hand out a new IP on restart, and the guard checks target this one.
    networks: { net: { ipv4_address: $CLIENT_IP } }
    depends_on: [caddy]
networks: { net: { ipam: { config: [{ subnet: 10.250.73.0/24 }] } } }
volumes: { pki: {} }
EOF
  "${DC[@]}" up -d xray caddy >/dev/null 2>&1
  for _ in $(seq 30); do
    "${DC[@]}" exec -T caddy test -s /data/caddy/pki/authorities/local/root.crt && break; sleep 1
  done
  "${DC[@]}" up -d client >/dev/null 2>&1; sleep 2

  local curl=(docker run --rm --network "$NET" curlimages/curl -sS -o /dev/null -w '%{http_code}' --max-time 15)
  via() { "${curl[@]}" --socks5-hostname client:1080 "$1" 2>&1 || true; }
  expect "decoy site returns 404" "$("${curl[@]}" -k https://vpn.test/ 2>&1 || true)" 404
  if [[ "$MODE" == proxy ]]; then
    expect "existing site still served" "$("${curl[@]}" -k https://vpn.test/anything 2>&1 || true)" 404
  fi
  if [[ "$MODE" == reality ]]; then
    expect "port 80 redirects" "$("${curl[@]}" http://vpn.test/ 2>&1 || true)" 301
  fi
  expect "tunnel to example.com" "$(via https://example.com/)" 200
  expect_not "RU domain blocked" "$(via https://ya.ru/)" 200
  expect_not "private IP blocked" "$(via http://172.17.0.1/)" 200

  # Guard: block the client's address, then allow it, then make sure rules are removed on stop.
  local client_ip
  client_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$NET\").IPAddress}}" "$P-client-1")
  expect "client has the fixed address" "$client_ip" "$CLIENT_IP"
  echo "$client_ip/32" > "$T/list.txt"; chmod 644 "$T/list.txt"
  "${DC[@]}" --profile guard up -d guard >/dev/null 2>&1; sleep 2
  local nft=(docker run --rm --network "container:$P-$entry-1" --cap-add NET_ADMIN --entrypoint nft "$GUARD_IMAGE")
  expect "guard loaded its table" "$("${nft[@]}" list tables | grep -c tunnelvision_guard || true)" 1
  "${DC[@]}" restart client >/dev/null 2>&1; sleep 2
  expect_not "guard blocks listed network" "$(via https://example.com/)" 200
  echo "$client_ip" > "$T/allow.txt"
  "${DC[@]}" --profile guard restart guard >/dev/null 2>&1; sleep 2
  "${DC[@]}" restart client >/dev/null 2>&1; sleep 2
  expect "guard allowlist wins" "$(via https://example.com/)" 200
  "${DC[@]}" --profile guard stop guard >/dev/null 2>&1
  expect "guard removes its table on stop" "$("${nft[@]}" list tables | grep -c tunnelvision_guard || true)" 0

  docker stats --no-stream --format "info [$MODE] xray memory: {{.MemUsage}}" "$P-xray-1"
  if [[ $FAILED != 0 ]]; then "${DC[@]}" --profile guard logs --no-color | tail -40; fi
}

for m in "${MODES[@]}"; do run_mode "$m"; done
docker image ls --format '{{.Repository}}:{{.Tag}} {{.Size}}' | grep -E "^(${XRAY_IMAGE}|${GUARD_IMAGE}) " || true
exit $FAILED
