# Connect your devices

| Device | App | Import |
|---|---|---|
| **Android** | [v2rayNG](https://github.com/2dust/v2rayNG/releases/latest) (file ending in `universal.apk`) or [Happ](https://github.com/Happ-proxy/happ-android/releases/latest/download/Happ.apk) | **+** → *Scan QR code* or *Import from clipboard* |
| **iPhone, iPad** | [Happ](https://apps.apple.com/app/happ-proxy-utility/id6504287215) | *Scan QR code* or paste the link |
| **Windows, macOS, Linux** | [v2rayN](https://github.com/2dust/v2rayN/releases/latest) | *Servers → Import Share Links from clipboard* |

<img src="images/npx.svg" alt="Run npx tunnelvision, enter your server and password, wait, scan the code with the VPN app, connect" width="100%">

```text
  Tunnelvision                 VPN app on your phone
 ┌─────────────┐              ┌─────────────┐
 │  ▄▄▄ ▄ ▄▄▄  │   scan  ───▶ │  + import   │ ──▶  Connect ──▶  ifconfig.me shows
 │  █▄█ ▀ █▄█  │              │             │                   the address of your server
 └─────────────┘              └─────────────┘
```

> [!IMPORTANT]
> The link **is** the key: anyone who has it can use the server. Send it only over a private channel.
> Lost a phone? Create a new link (**Replace the existing setup** in the app, or `-new-link`); every
> device then needs the new one.

**Need the link again?** Set the same server up once more, or run `tunnelvision link root@<server>`.

## Which apps work

The server uses XHTTP with Vision and **VLESS Encryption**, so the app must embed
**Xray-core 25.9 or newer**. Apps based on sing-box (Hiddify, sing-box, Karing, NekoBox in
sing-box mode) and Shadowrocket cannot connect. Reality mode additionally needs Reality support,
which every Xray-based app has.

## Android: v2rayNG

1. Install v2rayNG from [GitHub releases](https://github.com/2dust/v2rayNG/releases/latest)
   (it is not on Google Play; take the file ending in `universal.apk`).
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

The server keeps a ready configuration in `/opt/tunnelvision/client/client.json`.

1. Get `xray` 25.9.10 or newer from [Xray-core releases](https://github.com/XTLS/Xray-core/releases)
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
