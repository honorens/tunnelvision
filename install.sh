#!/usr/bin/env bash
# Turns a fresh Linux server into a working tunnelvision server.
#
#   curl -fsSL https://github.com/honorens/tunnelvision/releases/latest/download/install.sh | sudo bash
#   sudo ./install.sh vpn.example.com                   the same, with your own domain
#   sudo ./install.sh --mode reality vpn.example.com    Reality instead of TLS
#   sudo ./install.sh --new-link                        replace all keys (old links stop working)
#   sudo ./install.sh --link                            show the link again
#   sudo ./install.sh --uninstall                       remove tunnelvision (Docker stays)
#
# Without a domain it uses <server-ip>.sslip.io, which works out of the box.
# Running it again updates the server and keeps the link.
#
# Environment: BLOCK_RU, GUARD, OUTBOUND_IP, XRAY_IMAGE, GUARD_IMAGE (see setup.sh)
#              DEFAULT_DOMAIN=<domain for a new setup when none is given>
#              TUNNELVISION_DIR=/opt/tunnelvision  TUNNELVISION_RELEASE=<base URL of the release files>
set -Eeuo pipefail
umask 022

DIR=${TUNNELVISION_DIR:-/opt/tunnelvision}
RELEASE=${TUNNELVISION_RELEASE:-https://github.com/honorens/tunnelvision/releases/latest/download}
FILES=(VERSION install.sh setup.sh compose.yaml compose.proxy.yaml Dockerfile caddy guard)
VERIFY_SECONDS=${VERIFY_SECONDS:-120}
ACTION=install MODE='' DOMAIN='' NEW_LINK=0 EVENTS=0 TMP=''

usage() {
  cat <<'USAGE'
Usage: install.sh [--mode tls|reality] [--new-link] [domain]
       install.sh --link | --uninstall

  --mode MODE   tls (default) or reality
  --new-link    replace all keys; old links stop working
  --link        show the link of the installed server
  --uninstall   remove tunnelvision, its keys and certificates (Docker stays)
  --events      machine-readable progress, used by the tunnelvision apps

Without a domain, <server-ip>.sslip.io is used.
USAGE
}

# --- output -------------------------------------------------------------------------------
# With --events every line on stdout is "@tv <event> <arguments>"; everything else is on stderr.
if [[ -t 1 ]]; then BOLD=$'\e[1m' DIM=$'\e[2m' AMBER=$'\e[33m' GREEN=$'\e[32m' RED=$'\e[31m' OFF=$'\e[0m'
else BOLD='' DIM='' AMBER='' GREEN='' RED='' OFF=''; fi

emit() { printf '@tv %s\n' "$*"; }
step() { # id title
  if [[ $EVENTS == 1 ]]; then emit "step $1"; else printf '%s●%s %s\n' "$AMBER" "$OFF" "$2"; fi
}
warn() { # code message
  if [[ $EVENTS == 1 ]]; then emit "warn $1 $2"; else printf '%s!%s %s\n' "$AMBER" "$OFF" "$2" >&2; fi
}
die() { # code message
  trap - ERR
  if [[ $EVENTS == 1 ]]; then emit "error $1 $2"; else printf '%s✗ %s%s\n' "$RED" "$2" "$OFF" >&2; fi
  exit 1
}
trap 'die internal "Unexpected error in install.sh, line $LINENO."' ERR
trap '[[ -z "$TMP" ]] || rm -rf "$TMP"' EXIT

# Command output is only interesting when something fails, or as a log in the apps.
quiet() {
  # 9>&-: background services must not inherit the lock.
  if [[ $EVENTS == 1 ]]; then "$@" </dev/null >&2 9>&-; return; fi
  local log="$TMP/command.log"
  "$@" </dev/null >"$log" 2>&1 9>&- || { tail -n 20 "$log" >&2; return 1; }
}

# --- helpers ------------------------------------------------------------------------------
compose() { (cd "$DIR" && docker compose "$@"); }
installed() { [[ -s "$DIR/client/link.txt" && -s "$DIR/.env" ]]; }
setting() { sed -n "s/^$1=//p" "$DIR/.env"; }

# "curl --retry" gives up on dropped connections, and --retry-all-errors needs a newer curl.
download() { # url file
  local attempt
  for attempt in 1 2 3 4 5; do
    if curl -fsSL --connect-timeout 20 -o "$2" "$1"; then return 0; fi
    sleep "$attempt"
  done
  return 1
}

install_package() {
  if command -v apt-get >/dev/null; then
    quiet apt-get update -q && quiet env DEBIAN_FRONTEND=noninteractive apt-get install -yq "$@"
  elif command -v dnf >/dev/null; then quiet dnf install -yq "$@"
  elif command -v yum >/dev/null; then quiet yum install -yq "$@"
  else return 1; fi
}

public_ipv4() {
  local ip
  ip=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -nE 's/.* src ([0-9.]+).*/\1/p' | head -n1)
  # Many clouds give the machine a private address and translate it.
  if [[ -z "$ip" || "$ip" =~ ^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.) ]]; then
    ip=$(curl -4fsS --max-time 10 https://checkip.amazonaws.com || true)
  fi
  [[ "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 1
  printf '%s' "$ip"
}

# --- steps --------------------------------------------------------------------------------
check_system() {
  step check 'Checking the server'
  [[ $(uname -s) == Linux ]] || die unsupported_os 'tunnelvision needs a Linux server.'
  case "$(uname -m)" in
    x86_64|aarch64|arm64) ;;
    *) die unsupported_arch "Unsupported processor: $(uname -m). A 64-bit x86 or ARM server is needed." ;;
  esac
  # A brand-new server may still be installing its own updates.
  if command -v cloud-init >/dev/null; then cloud-init status --wait >/dev/null 2>&1 </dev/null || true; fi
  printf 'DPkg::Lock::Timeout "300";\nAcquire::Retries "5";\n' > "$TMP/apt.conf"
  export APT_CONFIG="$TMP/apt.conf"
  command -v curl >/dev/null || install_package curl ca-certificates ||
    die packages 'Could not install curl with the package manager of this server.'
}

check_ports() {
  command -v ss >/dev/null || return 0
  local port owner
  for port in 80 443; do
    owner=$(ss -H -ltnp "sport = :$port" 2>/dev/null | sed -nE 's/.*users:\(\("([^"]+)".*/\1/p' | head -n1)
    if [[ -n "$owner" ]]; then die port_busy "Port $port is already used by \"$owner\"."; fi
  done
}

install_docker() {
  step docker 'Preparing Docker'
  if ! command -v docker >/dev/null; then
    download https://get.docker.com "$TMP/get-docker.sh" ||
      die docker 'Could not download the Docker installer.'
    quiet sh "$TMP/get-docker.sh" || die docker 'Docker could not be installed on this server.'
  fi
  if ! docker info >/dev/null 2>&1; then
    if command -v systemctl >/dev/null; then quiet systemctl enable --now docker || true; fi
    docker info >/dev/null 2>&1 || die docker 'Docker is installed but does not start.'
  fi
  docker compose version >/dev/null 2>&1 || install_package docker-compose-plugin ||
    install_package docker-compose-v2 || die docker 'Docker is too old: the Compose plugin is missing.'
}

copy_files() {
  local src=''
  # Piped into bash there is no script file, so fetch the files of the latest release.
  if [[ -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]}" ]]; then src=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd); fi
  if [[ -z "$src" || ! -f "$src/setup.sh" ]]; then
    src="$TMP/release"; mkdir -p "$src"
    download "$RELEASE/tunnelvision-server.tar.gz" "$TMP/server.tar.gz" ||
      die download 'Could not download tunnelvision.'
    tar -xzf "$TMP/server.tar.gz" -C "$src"
  fi
  mkdir -p "$DIR"
  if [[ "$src" != "$(cd "$DIR" && pwd)" ]]; then
    local f
    for f in "${FILES[@]}"; do rm -rf "${DIR:?}/$f"; cp -R "$src/$f" "$DIR/$f"; done
  fi
}

# setup.sh prints the secret link, which must not end up in logs.
generate_config() { bash "$DIR/setup.sh" --force --mode "$MODE" "$DOMAIN" >/dev/null; }

configure() {
  step config 'Creating your keys'
  copy_files
  compose pull -q >&2 </dev/null || true   # setup.sh and "up" build what cannot be pulled
  if [[ $NEW_LINK == 0 ]] && installed; then return; fi
  # Containers of the previous setup hold the ports and the old keys.
  if [[ -s "$DIR/.env" ]]; then quiet compose down --remove-orphans; fi
  quiet generate_config || die config 'Could not create the server configuration.'
}

open_firewall() {
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep '^Status: active' >/dev/null; then
    quiet ufw allow 80/tcp; quiet ufw allow 443
  fi
  if command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    quiet firewall-cmd --permanent --add-service=http --add-service=https --add-port=443/udp
    quiet firewall-cmd --reload
  fi
}

start() {
  step start 'Starting the tunnel'
  open_firewall
  quiet compose up -d --remove-orphans || die start 'The containers did not start.'
}

# The decoy site answers 404 with a trusted certificate as soon as everything works.
verify() {
  step verify 'Getting a security certificate'
  local deadline=$((SECONDS + VERIFY_SECONDS)) code reason
  while ((SECONDS < deadline)); do
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 --resolve "$DOMAIN:443:127.0.0.1" "https://$DOMAIN/" || true)
    if [[ "$code" == 404 ]]; then return; fi
    sleep 2
  done
  # A crashing container is our problem, not one of the firewall or the domain.
  if [[ -n $(compose ps -q --status restarting --status exited) ]]; then
    compose logs --no-color --tail 20 >&2 || true
    die start 'A container keeps stopping.'
  fi
  reason=$(compose logs --no-color --tail 200 caddy 2>/dev/null | grep -oE '"detail":"[^"]+' | tail -n1 | cut -d'"' -f4 || true)
  warn certificate "No certificate for $DOMAIN yet.${reason:+ $reason}"
}

show_link() {
  local link; link=$(<"$DIR/client/link.txt")
  if [[ $EVENTS == 1 ]]; then emit "domain $(setting DOMAIN)"; emit "link $link"; return; fi
  printf '\n%s✓ Your server is set up.%s Import this link in your VPN app:\n\n%s%s%s\n\n' "$GREEN" "$OFF" "$BOLD" "$link" "$OFF"
  if [[ -t 1 ]] && { command -v qrencode >/dev/null || install_package qrencode >/dev/null 2>&1; }; then
    qrencode -t ANSIUTF8 -m 1 "$link"
  fi
  printf '%sAnyone with this link can use your server: share it only privately.\n' "$DIM"
  printf 'Apps: https://github.com/honorens/tunnelvision/blob/main/docs/clients.md%s\n' "$OFF"
}

choose_domain() {
  local ip answer=''
  if installed && [[ $NEW_LINK == 0 ]]; then
    # Another domain or mode needs new keys; never break working links silently.
    if [[ -n "$DOMAIN" && "$DOMAIN" != "$(setting DOMAIN)" || -n "$MODE" && "$MODE" != "$(setting MODE)" ]]; then
      die exists "This server is already set up for $(setting DOMAIN) ($(setting MODE) mode). Create a new link to replace it."
    fi
  fi
  if installed; then
    DOMAIN=${DOMAIN:-$(setting DOMAIN)} MODE=${MODE:-$(setting MODE)}
  fi
  MODE=${MODE:-tls} DOMAIN=${DOMAIN:-${DEFAULT_DOMAIN:-}}
  if [[ -z "$DOMAIN" ]]; then
    ip=$(public_ipv4) || die no_ipv4 'This server has no public IPv4 address.'
    DOMAIN="${ip//./-}.sslip.io"
    if [[ $EVENTS == 0 ]] && { : </dev/tty; } 2>/dev/null; then
      printf 'Domain that points to %s [%s%s%s]: ' "$ip" "$BOLD" "$DOMAIN" "$OFF" >/dev/tty
      read -r answer </dev/tty || true
      DOMAIN=${answer:-$DOMAIN}
    fi
  fi
}

main() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --mode) [[ $# -ge 2 ]] || die usage '--mode needs tls or reality'; MODE=$2; shift ;;
      --new-link) NEW_LINK=1 ;;
      --link) ACTION='link' ;;
      --uninstall) ACTION=uninstall ;;
      --events) EVENTS=1 ;;
      -h|--help) usage; exit ;;
      -*) die usage "Unknown option: $1" ;;
      *) DOMAIN=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]'); DOMAIN=${DOMAIN%.} ;;
    esac
    shift
  done
  [[ "$MODE" =~ ^(|tls|reality)$ ]] || die usage 'The mode must be tls or reality.'
  [[ -z "$DOMAIN" || "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]] ||
    die usage "\"$DOMAIN\" is not a domain name."
  [[ $EUID == 0 ]] || die not_root 'Administrator rights are needed: run this with sudo.'
  TMP=$(mktemp -d)

  # Two installers at once would corrupt the setup; the second one waits.
  if command -v flock >/dev/null; then exec 9>/var/lock/tunnelvision.lock; flock 9; fi

  case "$ACTION" in
    link)
      installed || die not_installed 'tunnelvision is not installed on this server.'
      show_link ;;
    uninstall)
      [[ -d "$DIR" ]] || die not_installed 'tunnelvision is not installed on this server.'
      step remove 'Removing tunnelvision'
      if [[ -s "$DIR/.env" ]]; then quiet compose down -v --remove-orphans || die docker 'The containers could not be removed.'; fi
      rm -rf "$DIR"
      if [[ $EVENTS == 0 ]]; then printf '%s✓ Removed.%s\n' "$GREEN" "$OFF"; fi ;;
    install)
      check_system
      choose_domain
      [[ -s "$DIR/.env" ]] || check_ports
      install_docker
      configure
      start
      verify
      show_link ;;
  esac
}

main "$@"
