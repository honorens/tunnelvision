#!/bin/sh
# Drops traffic from known scanner networks to the public web ports only (SSH is never touched).
# Runs in the host network namespace with CAP_NET_ADMIN and owns one nftables table.
# Works for services on the host network and for ports published by Docker.
set -eu

TABLE=tunnelvision_guard
LIST=${GUARD_LIST:-/etc/tunnelvision/scanners.txt}
ALLOW=${GUARD_ALLOW_FILE:-/etc/tunnelvision/allow.txt}
URL=${GUARD_LIST_URL-https://raw.githubusercontent.com/honorens/tunnelvision/main/guard/scanners.txt}
PORTS=${GUARD_PORTS:-80,443}
MIN=${GUARD_MIN_ENTRIES:-50}
INTERVAL=${GUARD_INTERVAL:-86400}
CURRENT=/tmp/scanners.txt

log() { echo "guard: $*"; }

# Valid CIDRs of one family (4 or 6); overly broad prefixes are skipped.
cidrs() {
  [ -f "$1" ] || return 0
  awk -v fam="$2" '
    { sub(/#.*/, ""); gsub(/[ \t\r]/, "") }
    $0 == "" { next }
    fam == 4 && /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+(\/[0-9]+)?$/ {
      if (split($0, p, "/") == 2 && (p[2] < 8 || p[2] > 32)) next; print; next }
    fam == 6 && /^[0-9a-fA-F:]*:[0-9a-fA-F:]*(\/[0-9]+)?$/ {
      if (split($0, p, "/") == 2 && (p[2] < 16 || p[2] > 128)) next; print }
  ' "$1" | sort -u | tr '\n' ',' | sed 's/,$//'
}

set_def() { # name type elements
  printf '  set %s { type %s; flags interval; auto-merge;' "$1" "$2"
  [ -z "$3" ] || printf ' elements = { %s }' "$3"
  printf ' }\n'
}

apply() { # list file
  for f in "$1" "$ALLOW"; do
    [ ! -e "$f" ] || cat "$f" >/dev/null || { log "cannot read $f"; return 1; }
  done
  s4=$(cidrs "$1" 4); s6=$(cidrs "$1" 6)
  count=$(printf '%s,%s' "$s4" "$s6" | tr ',' '\n' | grep -c . || true)
  if [ "$count" -lt "$MIN" ]; then log "rejecting $1: $count networks (< $MIN)"; return 1; fi
  {
    echo "table inet $TABLE"
    echo "delete table inet $TABLE"
    echo "table inet $TABLE {"
    set_def allow4 ipv4_addr "$(cidrs "$ALLOW" 4)"
    set_def allow6 ipv6_addr "$(cidrs "$ALLOW" 6)"
    set_def scan4 ipv4_addr "$s4"
    set_def scan6 ipv6_addr "$s6"
    # prerouting/raw: before conntrack and DNAT, so it also covers ports published by Docker.
    echo "  chain prerouting {"
    echo "    type filter hook prerouting priority raw; policy accept;"
    echo "    meta l4proto { tcp, udp } th dport { $PORTS } jump filter"
    echo "  }"
    echo "  chain filter {"
    echo "    ip saddr @allow4 return"
    echo "    ip6 saddr @allow6 return"
    echo "    ip saddr @scan4 counter drop"
    echo "    ip6 saddr @scan6 counter drop"
    echo "  }"
    echo "}"
  } > /tmp/ruleset.nft
  nft -c -f /tmp/ruleset.nft && nft -f /tmp/ruleset.nft
  log "blocking $count networks on ports $PORTS"
}

refresh() {
  [ -n "$URL" ] || return 0
  if wget -q -T 30 -O /tmp/new.txt "$URL" && apply /tmp/new.txt; then
    mv /tmp/new.txt "$CURRENT"
  else
    log "refresh from $URL failed; keeping the current list"
  fi
}

cleanup() { nft delete table inet "$TABLE" 2>/dev/null || true; log "rules removed"; exit 0; }
trap cleanup INT TERM

cp "$LIST" "$CURRENT"
apply "$CURRENT"
while :; do
  refresh
  sleep "$INTERVAL" & wait $! || true
done
