<p align="center"><img src="docs/images/hero.svg" alt="tunnelvision: your own VPN server in a few minutes" width="100%"></p>

<p align="center">
  <a href="https://github.com/honorens/tunnelvision/releases/latest"><b>Download</b></a> ·
  <a href="docs/install.md">Install guide</a> ·
  <a href="docs/clients.md">Connect your devices</a> ·
  <a href="docs/troubleshooting.md">Something is wrong</a> ·
  <a href="docs/advanced.md">For experts</a>
</p>

## How it works

<img src="docs/images/steps.svg" alt="1. Enter your server. 2. Wait a few minutes. 3. Scan the code." width="100%">

## What you need

| | |
|---|---|
| 🖥️ **A server** | The smallest VPS with **Ubuntu** or **Debian** and nothing else on it. The hosting provider sends you its *address* and *password*. |
| 🌐 **A domain** | Optional. Without one you get a free name automatically. |

## Install

| 🖱️ [App](#with-the-app) | ⌨️ [`npx tunnelvision`](#with-npx) | 🖥️ [On the server](#on-the-server-itself) |
|:---:|:---:|:---:|
| buttons, no typing of commands | one line in your terminal | one line on the server |

### With the app

| Your device | Download |
|---|---|
| **Windows** 10, 11 | [Tunnelvision-windows-amd64.exe](https://github.com/honorens/tunnelvision/releases/latest/download/Tunnelvision-windows-amd64.exe) |
| **macOS** | [Tunnelvision-macos.zip](https://github.com/honorens/tunnelvision/releases/latest/download/Tunnelvision-macos.zip) |
| **Linux** | [Tunnelvision-linux-amd64.tar.gz](https://github.com/honorens/tunnelvision/releases/latest/download/Tunnelvision-linux-amd64.tar.gz) |
| **Android** 7 or newer | [Tunnelvision-android.apk](https://github.com/honorens/tunnelvision/releases/latest/download/Tunnelvision-android.apk) |
| **iPhone, iPad** | [build it with Xcode](docs/install.md#iphone-and-ipad) (not in the App Store) |

The computer may warn about an unknown developer: [what to press](docs/install.md#first-start).

<p align="center">
  <img src="docs/images/screens/form.png" alt="The form with server address, password and domain" width="49%">
  <img src="docs/images/screens/done.png" alt="The finished setup with a QR code" width="49%">
</p>

### With npx

Have [Node.js](https://nodejs.org)? One line on your computer is enough:

```sh
npx tunnelvision
```

<img src="docs/images/npx.svg" alt="Run npx tunnelvision, enter your server and password, wait, scan the code with the VPN app, connect" width="100%">

To keep it: `npm install -g tunnelvision`. No Node.js? Download the same
[command line app](docs/install.md#command-line-app) as a single file.

### On the server itself

```sh
curl -fsSL https://github.com/honorens/tunnelvision/releases/latest/download/install.sh | sudo bash
```

## Then connect

| Your device | VPN app | |
|---|---|---|
| **Android** | v2rayNG | [Download](https://github.com/2dust/v2rayNG/releases/latest) (the file ending in `universal.apk`) |
| | or Happ | [Download](https://github.com/Happ-proxy/happ-android/releases/latest/download/Happ.apk) |
| **iPhone, iPad** | Happ | [App Store](https://apps.apple.com/app/happ-proxy-utility/id6504287215) |
| **Windows** | v2rayN | [Download](https://github.com/2dust/v2rayN/releases/latest/download/v2rayN-windows-64.zip) |
| **macOS** (M1 and newer) | v2rayN | [Download](https://github.com/2dust/v2rayN/releases/latest/download/v2rayN-macos-arm64.dmg) |
| **Linux** | v2rayN | [Download](https://github.com/2dust/v2rayN/releases/latest/download/v2rayN-linux-64.deb) |

Open it, scan the QR code or paste the link, press connect. Step by step: [docs/clients.md](docs/clients.md).

> [!IMPORTANT]
> The link is the key to your server. Share it only privately.

## What it does for you

<img src="docs/images/flow.svg" alt="Your devices reach the internet through an encrypted tunnel to your server. Scanners see only a 404 page." width="100%">

- **Looks like an ordinary website.** Real certificate, port 443, and a plain 404 page for everyone without the key.
- **Yours alone.** The app talks only to your server; there is no account, panel or tracking.
- **Small and safe.** Three locked-down containers, about 20 MB of memory for the VPN itself.
- **Safe to repeat.** Run the setup again to update; your link stays the same.

Built on [Xray](https://github.com/XTLS/Xray-core) (VLESS + XHTTP + Vision with VLESS Encryption) and
[Caddy](https://caddyserver.com). Modes, options and internals: [docs/advanced.md](docs/advanced.md).
Working on the code: [docs/development.md](docs/development.md).

## License

MIT, see [LICENSE](LICENSE). The app includes the [Overpass](https://github.com/RedHatOfficial/Overpass)
fonts under the [SIL Open Font License](internal/gui/fonts/OFL.txt).
