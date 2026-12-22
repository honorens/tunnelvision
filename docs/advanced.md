# For experts

## Images

| Image | Contents | Size |
|---|---|---|
| `ghcr.io/honorens/tunnelvision` | official Xray release binary (SHA-256 verified) + `geoip.dat` on `scratch`; ~20 MiB RAM | ~49 MB |
| `ghcr.io/honorens/tunnelvision-guard` | Alpine + nftables + `guard.sh` + bundled scanner list | ~18 MB |

Both are published for `linux/amd64` and `linux/arm64`.

## Modes

**TLS** (default)

```text
             :443 ┌─────────┐  secret path   ┌──────┐
 client ─────────▶│  Caddy  │───────────────▶│ Xray │──▶ internet
 anyone else ────▶│  (TLS)  │──▶ 404         └──────┘
                  └─────────┘                127.0.0.1
```

Caddy terminates TLS with a certificate for your domain and forwards only the secret XHTTP path.

**Reality** (`--mode reality`, in the app **More options → Reality mode**)

```text
             :443 ┌───────────┐
 client ─────────▶│   Xray    │──▶ internet
 anyone else ────▶│ (Reality) │───────────────▶┌───────┐
                  └───────────┘  byte for byte │ Caddy │──▶ 404
                                               └───────┘ 127.0.0.1:8443
```

Clients with the Reality key get the tunnel; any other TLS connection is forwarded to Caddy, which
serves your domain with its real certificate. The SNI is your own domain ("self-SNI"), so the server
never impersonates a third-party site. Caddy still needs port 80 for the ACME HTTP-01 challenge.

**Proxy** (`setup.sh --mode proxy`): see [below](#behind-an-existing-web-server).

In all modes: `flow: xtls-rprx-vision`, VLESS Encryption (X25519 auth), egress over IPv4 only, private
ranges blocked (clients cannot reach services on the VPS loopback), and by default Russian
destinations blackholed (`.ru`, `.su`, `.xn--p1ai`, `geoip:ru`).

## What the installer does

```text
 your computer or phone                        server
 ──────────────────────                        ──────────────────────────────────────
 app / CLI ── SSH ── install.sh + files ─────▶ check   system, free ports 80 and 443
     ▲                                         docker  get.docker.com, if missing
     │                                         config  setup.sh ─▶ /opt/tunnelvision
     │                                         start   ufw/firewalld rules, compose up
     └──────────── progress, link ──────────── verify  valid certificate, 404 page
```

- The server files are embedded in the apps, so an app always installs exactly its own version.
  The one-line command downloads them from the latest release.
- The password is sent only after the host key is accepted, travels over standard input and is never stored.
- An installation is only replaced on request (`--new-link`); otherwise running it again updates it.

| `install.sh` | Effect |
|---|---|
| `--mode tls\|reality` | see [Modes](#modes) |
| `--new-link` | replace all keys and apply the options below |
| `--link`, `--uninstall` | show the link; remove everything except Docker |
| `BLOCK_RU=0` | do not blackhole Russian destinations (CLI: `-allow-ru`) |
| `OUTBOUND_IP=203.0.113.7` | send traffic out through a second public IPv4 |
| `GUARD=0` | no guard container |
| `XRAY_IMAGE=…`, `GUARD_IMAGE=…` | use other images |

Variables go after `sudo`: `sudo BLOCK_RU=0 bash /opt/tunnelvision/install.sh --new-link`.

## By hand

`setup.sh` only generates files; you need Docker with the Compose plugin and a domain with an A record.

```sh
git clone https://github.com/honorens/tunnelvision && cd tunnelvision
./setup.sh vpn.example.com                  # or: ./setup.sh --mode reality vpn.example.com
docker compose up -d
```

It writes `xray/config.json`, `.env`, `allow.txt` and `client/` (`link.txt`, `client.json`,
`caddy.txt`). These contain secrets and are git-ignored. After `./setup.sh --force`, which regenerates
all keys, run `docker compose up -d --force-recreate`.

## Behind an existing web server

```text
             :443 ┌──────────────┐  secret path   ┌──────────────┐
 client ─────────▶│  your Caddy  │───────────────▶│ tunnelvision │──▶ internet
 visitors ───────▶│              │──▶ your sites  └──────────────┘
                  └──────────────┘        Docker network "web"
```

```sh
PROXY_NETWORK=web ./setup.sh --mode proxy vpn.example.com
docker compose up -d                      # starts the container "tunnelvision" on network "web"
```

Paste `client/caddy.txt` into the site block of `vpn.example.com` and reload Caddy. No ports are
published. A subdomain covered by an existing wildcard certificate works well: no new certificate is
issued, so the name does not appear in Certificate Transparency logs, and every other path on that
host keeps going to the site's normal handlers. Response compression (`encode`) in the block is fine.

`PROXY_NETWORK`, `PROXY_UPSTREAM` and `XRAY_PORT` set the network, container name and port. The guard
is off in this mode unless you set `GUARD=1`.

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
- `allow.txt` lists addresses that are never blocked; the setup adds your SSH client address.
  Run `docker compose restart guard` after editing it.
- `docker compose exec guard nft list table inet tunnelvision_guard` shows the rules and drop counters.
