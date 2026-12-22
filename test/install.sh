#!/usr/bin/env bash
# End-to-end test of the whole user journey: the CLI logs in to an empty Ubuntu server over SSH,
# installs Docker and tunnelvision, and gets a link. The "server" is a container with systemd.
#   test/install.sh             ports 127.0.0.1:2222 and 127.0.0.1:443 must be free
#   KEEP=1 test/install.sh      keep the server: ssh -p 2222 root@127.0.0.1 (password: test-password)
set -Eeuo pipefail
cd "$(dirname "$0")/.."
NAME=tunnelvision-install-test
T=$(mktemp -d /tmp/tunnelvision-install.XXXXXX)
export TUNNELVISION_PASSWORD=test-password
CLI=${CLI:-$T/tunnelvision}

cleanup() { docker rm -fv "$NAME" >/dev/null 2>&1 || true; }
finish() {
  local code=$?
  [[ $code == 0 ]] || docker exec "$NAME" bash -c 'cd /opt/tunnelvision && docker compose ps -a && docker compose logs --tail 20' 2>&1 | tail -n 40 || true
  [[ -n "${KEEP:-}" ]] || { cleanup; rm -rf "$T"; }
  exit $code
}
trap finish EXIT
fail() { echo "FAIL $1"; exit 1; }
pass() { echo "PASS $1"; }
server() { docker exec "$NAME" "$@"; }

mkdir -p "$T/home" "$T/context"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -pkeyopt ec_param_enc:named_curve -nodes -days 30 -subj '/CN=tunnelvision test' \
  -keyout "$T/context/root.key" -out "$T/context/root.crt" 2>/dev/null
# The only difference to a real server: certificates come from this test CA instead of Let's Encrypt.
awk '{print}
  /^\tadmin off/ {print "\tpki {\n\t\tca local {\n\t\t\troot {\n\t\t\t\tcert /test/root.crt\n\t\t\t\tkey /test/root.key\n\t\t\t}\n\t\t}\n\t}"}
  /^\{\$DOMAIN\} \{$/ {print "\ttls internal"}' caddy/tls.Caddyfile > "$T/context/Caddyfile"
grep -q 'tls internal' "$T/context/Caddyfile"
cat > "$T/context/compose.test.yaml" <<'YAML'
services:
  caddy:
    volumes:
      - /test/Caddyfile:/etc/caddy/Caddyfile:ro
      - /test:/test:ro
YAML
cat > "$T/context/Dockerfile" <<'DOCKER'
FROM ubuntu:24.04
RUN apt-get update -q && apt-get install -yq --no-install-recommends systemd systemd-sysv dbus openssh-server sudo \
      iproute2 ca-certificates && rm -rf /var/lib/apt/lists/* \
 && echo 'root:test-password' | chpasswd && useradd -m -s /bin/bash -G sudo admin && echo 'admin:test-password' | chpasswd \
 && printf 'PermitRootLogin yes\nSetEnv COMPOSE_FILE=compose.yaml:/test/compose.test.yaml\n' > /etc/ssh/sshd_config.d/test.conf \
 && systemctl enable ssh
COPY root.crt /usr/local/share/ca-certificates/tunnelvision-test.crt
RUN update-ca-certificates >/dev/null 2>&1
COPY . /test
CMD ["/sbin/init"]
DOCKER

[[ -x "$CLI" ]] || CGO_ENABLED=0 go build -o "$CLI" ./cmd/tunnelvision
docker build -q -t "$NAME" "$T/context" >/dev/null
cleanup
docker run -d --name "$NAME" --privileged --tmpfs /run --tmpfs /tmp -v /var/lib/docker -v /var/lib/containerd \
  -p 127.0.0.1:2222:22 -p 127.0.0.1:443:443 "$NAME" >/dev/null
for _ in $(seq 30); do server systemctl is-active -q ssh 2>/dev/null && break; sleep 1; done

FINGERPRINT=$(server ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub | cut -d' ' -f2)
# A separate home directory: the test never touches the keys and known hosts of the developer.
cli() { env HOME="$T/home" XDG_CONFIG_HOME="$T/home/.config" SSH_AUTH_SOCK='' "$CLI" "$@"; }
tv() { cli "$1" -fingerprint "$FINGERPRINT" "${@:2}" 2>"$T/stderr"; }
error() { tr '\n' ' ' < "$T/stderr"; }

if cli install -fingerprint SHA256:wrong root@127.0.0.1:2222 2>/dev/null; then fail 'wrong fingerprint accepted'; fi
pass 'a wrong fingerprint is refused'

if TUNNELVISION_PASSWORD=wrong tv install root@127.0.0.1:2222; then fail 'wrong password accepted'; fi
grep -q 'did not let us in' "$T/stderr" || fail "wrong password: $(error)"
pass 'a wrong password is explained'

LINK=$(tv install -domain vpn.test root@127.0.0.1:2222) || fail "install: $(error)"
[[ "$LINK" == vless://*@vpn.test:443?* ]] || fail "not a link: $LINK"
if grep -q '✗ .*\(certificate\|reached\)' "$T/stderr"; then fail "server not reachable: $(error)"; fi
if grep -qF "${LINK:8:36}" "$T/stderr"; then fail 'the secret is in the log'; fi
pass 'Docker and tunnelvision installed on an empty server, certificate valid, port 443 reachable'

[[ $(server docker ps -q | wc -l) -eq 3 ]] || fail "containers: $(server docker ps)"
pass 'xray, caddy and guard are running'

[[ $(tv install root@127.0.0.1:2222) == "$LINK" ]] || fail "update: $(error)"
pass 'running it again keeps the link'

if tv install -domain other.test root@127.0.0.1:2222; then fail 'another domain replaced a working setup'; fi
grep -q 'already set up for vpn.test' "$T/stderr" || fail "other domain: $(error)"
pass 'another domain does not silently break links'

[[ $(tv link admin@127.0.0.1:2222) == "$LINK" ]] || fail "sudo user: $(error)"
pass 'a user with sudo gets the link'

NEW=$(tv install -new-link root@127.0.0.1:2222) || fail "new link: $(error)"
[[ "$NEW" == vless://*@vpn.test:443?* && "$NEW" != "$LINK" ]] || fail 'the link did not change'
server docker exec tunnelvision-xray-1 /xray version >/dev/null
STARTED=$(server docker inspect -f '{{.State.StartedAt}}' tunnelvision-xray-1)
GENERATED=$(server date -u -r /opt/tunnelvision/xray/config.json +%FT%T)
[[ "$STARTED" > "$GENERATED" ]] ||
  fail 'xray still runs with the old keys'
pass 'a new link replaces the keys'

tv uninstall root@127.0.0.1:2222 >/dev/null || fail "uninstall: $(error)"
[[ -z $(server docker ps -aq) ]] || fail 'containers were left behind'
server test ! -e /opt/tunnelvision || fail 'files were left behind'
pass 'uninstall removes everything'

# The one-line installation, with the files served locally instead of from GitHub.
"$CLI" bundle "$T/tunnelvision-server.tar.gz"
docker cp -q "$T/tunnelvision-server.tar.gz" "$NAME:/test/"
docker exec -i -e TUNNELVISION_RELEASE=file:///test -e COMPOSE_FILE=compose.yaml:/test/compose.test.yaml \
  "$NAME" bash -s -- vpn.test < install.sh > "$T/oneliner" 2>&1 || fail "one-liner: $(tail -n 5 "$T/oneliner")"
grep -q '^vless://.*@vpn.test:443' "$T/oneliner" || fail "one-liner printed no link: $(tail -n 5 "$T/oneliner")"
pass 'curl | bash installs from the release files'
