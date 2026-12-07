# Connecting clients

`setup.sh` writes everything a client needs to `client/` next to it (mode 600, git-ignored):

| File | Format | Used by |
|---|---|---|
| `client/link.txt` | one `vless://` URI | phone and desktop apps: paste it or scan it as a QR code |
| `client/client.json` | Xray client config | the `xray` command line client on Linux, macOS, Windows |
| `client/caddy.txt` | Caddyfile snippet | proxy mode only: the server side for your existing Caddy |

The link **is** the credential: anyone who has it can use the server. Send it only over a
private channel, and rotate it with `./setup.sh --force <domain>` + `docker compose up -d`
(every client then needs the new link).

## Getting the link off the server

```sh
ssh my-server cat /path/to/tunnelvision/client/link.txt                         # text
ssh my-server cat /path/to/tunnelvision/client/link.txt | qrencode -t ansiutf8  # QR in the terminal
ssh my-server cat /path/to/tunnelvision/client/link.txt | qrencode -o vpn.png   # QR as an image
```

`qrencode` is in Homebrew, apt, dnf and pacman. Delete QR images after scanning.

## Client requirements

The server uses XHTTP with Vision and **VLESS Encryption**, so the app must embed
**Xray-core 25.9 or newer**. Apps based on sing-box (Hiddify, sing-box, Karing, NekoBox in
sing-box mode) and Shadowrocket cannot connect. Reality mode additionally needs Reality support,
which every Xray-based app has.

## Android: v2rayNG

1. Install v2rayNG from [GitHub releases](https://github.com/2dust/v2rayNG/releases) or Google Play.
2. Copy the link, then **+ → Import config from clipboard** (or **Scan QR code**).
3. Tap the profile, then the connect button; allow the VPN permission.

## Windows, macOS, Linux: v2rayN

1. Download v2rayN from [GitHub releases](https://github.com/2dust/v2rayN/releases)
   (`windows-64`, `macos-arm64`, `linux-64` and others; it bundles Xray-core).
2. Copy the link, then **Servers → Import Share Links from clipboard** (Ctrl+V in the server list).
3. Select the server, then set **System proxy → Set system proxy**, or enable **TUN** mode to
   route every application.

## iOS and iPadOS

iOS apps are closed source, so check the app's release notes for "VLESS Encryption" or an
Xray-core version of 25.9 or newer. Xray-based apps such as Happ, Streisand, v2RayTun and V2Box
import `vless://` links from the clipboard or a QR code. If an app imports the link but cannot
connect, it most likely lacks VLESS Encryption; try another app.

## Command line: Xray with client.json

1. Get `xray` 25.9+ from [Xray-core releases](https://github.com/XTLS/Xray-core/releases)
   (the zip includes `geoip.dat`, which `client.json` uses) or `brew install xray`.
2. Run `xray run -c client.json`.
3. Point applications at SOCKS5 `127.0.0.1:10808` or HTTP `127.0.0.1:10809`, for example
   `curl --socks5-hostname 127.0.0.1:10808 https://ifconfig.me`.

## Routing: Russian sites go direct

With `BLOCK_RU=1` (the default) the server refuses Russian destinations, so they must bypass
the tunnel on the client. `client.json` already does this. In apps, add a **direct** routing rule:

- domains: `domain:ru`, `domain:su`, `domain:xn--p1ai`
- IPs: `geoip:ru`, `geoip:private`

In v2rayNG: **Settings → Routing settings**; in v2rayN: **Settings → Routing setting**
(add the rule to the active rule set). Without it, Russian sites simply do not open through
the tunnel.

## Checking the connection

Open <https://ifconfig.me> with the tunnel on: it should show the server's IPv4 address.
