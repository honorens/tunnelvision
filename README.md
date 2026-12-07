# tunnelvision

A minimal self-hosted VLESS server: **Xray** (VLESS + XHTTP + Vision with VLESS Encryption)
with **Caddy** (automatic Let's Encrypt TLS) and an optional nftables **guard** against
known scanner networks. Containers only, one setup script, no panel.

| Image | Contents | Size |
|---|---|---|
| `ghcr.io/honorens/tunnelvision` | official Xray release binary (SHA-256 verified) + `geoip.dat` on `scratch`; ~20 MiB RAM | ~49 MB |
| `ghcr.io/honorens/tunnelvision-guard` | Alpine + nftables + `guard.sh` + bundled scanner list | ~18 MB |

Both are published for `linux/amd64` and `linux/arm64`.

## Modes

**TLS** (default). Caddy terminates TLS on port 443 with a certificate for your domain and
forwards only the secret XHTTP path to Xray on `127.0.0.1`. Everything else returns 404.

**Reality** (`--mode reality`). Xray owns TCP 443 and uses Reality instead of a regular TLS
server. Clients that present the Reality key get the tunnel; any other TLS connection
(browsers, scanners) is forwarded byte for byte to Caddy on `127.0.0.1:8443`, which serves
your domain with its real certificate and a 404 page. The SNI is your own domain
("self-SNI"), so the server never impersonates a third-party site. Caddy still needs port 80
for the ACME HTTP-01 challenge.

**Proxy** (`--mode proxy`). For a server that already runs a reverse proxy on 80/443. Only
the Xray container starts, on the proxy's Docker network (`PROXY_NETWORK`, default `web`), and
`client/caddy.txt` is the snippet that forwards the secret path to it. No ports are published.

In all modes: `flow: xtls-rprx-vision`, VLESS Encryption (X25519 auth), egress over IPv4 only,
private ranges blocked (clients cannot reach services on the VPS loopback), and optionally
Russian destinations blackholed (`.ru`, `.su`, `.xn--p1ai`, `geoip:ru`).

## Requirements

- A VPS with Docker and the Compose plugin; ports 80/tcp and 443/tcp (+443/udp in TLS mode) open.
- A domain with an A record pointing to the VPS and no AAAA record.
  Without a domain, `<ip-with-dashes>.sslip.io` (for example `203-0-113-7.sslip.io`) works.

## Usage

```sh
git clone https://github.com/honorens/tunnelvision && cd tunnelvision
./setup.sh vpn.example.com                  # or: ./setup.sh --mode reality vpn.example.com
docker compose up -d
```

`setup.sh` prints the `vless://` link (and a QR code if `qrencode` is installed) and writes
`xray/config.json`, `.env`, `allow.txt` and `client/` (`link.txt`, `client.json`, `caddy.txt`).
These contain secrets and are git-ignored. How to connect phones and computers:
[docs/clients.md](docs/clients.md).

| Option | Effect |
|---|---|
| `--mode tls\|reality\|proxy` | see [Modes](#modes), default `tls` |
| `--force` | regenerate all keys; old links stop working |
| `OUTBOUND_IP=203.0.113.7` | send traffic out through a second public IPv4 |
| `BLOCK_RU=0` | do not blackhole Russian destinations |
| `GUARD=0\|1` | guard container; on by default except in proxy mode |
| `PROXY_NETWORK=web`, `PROXY_UPSTREAM=tunnelvision`, `XRAY_PORT=…` | proxy mode: network, container name, port |
| `XRAY_IMAGE=…`, `GUARD_IMAGE=…` | use other images; `docker compose build` builds locally |

## Behind an existing Caddy

```sh
PROXY_NETWORK=web ./setup.sh --mode proxy vpn.example.com
docker compose up -d                      # starts the container "tunnelvision" on network "web"
```

Paste `client/caddy.txt` into the site block of `vpn.example.com` and reload Caddy. A subdomain
covered by an existing wildcard certificate works well: no new certificate is issued, so the name
does not appear in Certificate Transparency logs, and every other path on that host keeps going
to the site's normal handlers. Response compression (`encode`) in the block is fine.

## Guard

The guard drops packets from known scanner networks, **only on ports 80 and 443**, so it can
never lock you out of SSH. It filters in `prerouting` before Docker's DNAT, so it covers every
service on those ports, including ones published by other containers. It owns a single nftables
table (`inet tunnelvision_guard`) that is removed when the container stops.

- The list is `guard/scanners.txt` in this repository. `guard/update.py` rebuilds it from the
  upstream sources listed in its header; the `blocklist` workflow runs it daily and opens a pull
  request, so every change is reviewed before it reaches servers.
- The container starts with the list bundled in the image and then refreshes it daily from
  this repository (`GUARD_LIST_URL`). A download that is invalid or has fewer than 50 networks
  is ignored and the current rules stay in place.
- `allow.txt` lists addresses that are never blocked; `setup.sh` adds your SSH client address.
  Run `docker compose restart guard` after editing it.
- `docker compose exec guard nft list table inet tunnelvision_guard` shows the rules and drop counters.

## Clients

Apps embedding Xray-core 25.9 or newer: v2rayNG (Android), v2rayN (Windows, macOS, Linux),
Xray-based iOS apps, or `xray run -c client/client.json`. Step-by-step instructions, routing
for Russian sites and how to get the link off the server: [docs/clients.md](docs/clients.md).

## Testing

```sh
./test/e2e.sh            # all modes; ./test/e2e.sh proxy for one
```

Runs everything in Docker without a VPS: `setup.sh` for `vpn.test`, Caddy with an internal CA,
an Xray client built from the generated link. It checks the tunnel, the 404 decoy, the port 80
redirect (Reality), proxy mode behind a separate Caddy with compression, blocked Russian and
private destinations, and that the guard blocks a listed
client, honours `allow.txt` and removes its rules on stop. CI runs the same test before publishing.

## CI

- `image.yml` resolves the latest Xray release, runs the end-to-end test and pushes both images
  on `main`, on `v*` tags and weekly. Tags: `latest`, `xray-<version>`, `<semver>`, `sha-<commit>`.
- `blocklist.yml` refreshes `guard/scanners.txt` daily through a pull request.
- Dependabot keeps actions and base images current.

## License

MIT, see [LICENSE](LICENSE).
