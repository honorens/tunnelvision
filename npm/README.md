<p align="center"><img src="https://raw.githubusercontent.com/honorens/tunnelvision/main/docs/images/hero.svg" alt="tunnelvision: your own VPN server in a few minutes" width="100%"></p>

```sh
npx tunnelvision
```

Answer a few questions, wait a few minutes, scan the QR code. You need a server (VPS) with Ubuntu or
Debian; its address and password come from your hosting provider. A domain is optional.

<img src="https://raw.githubusercontent.com/honorens/tunnelvision/main/docs/images/npx.svg" alt="Run npx tunnelvision, enter your server and password, wait, scan the code with the VPN app, connect" width="100%">

VPN apps for the code: [v2rayNG](https://github.com/2dust/v2rayNG/releases/latest) (Android),
[Happ](https://apps.apple.com/app/happ-proxy-utility/id6504287215) (iPhone),
[v2rayN](https://github.com/2dust/v2rayN/releases/latest) (Windows, macOS, Linux).

To keep it installed: `npm install -g tunnelvision`

| Command | What it does |
|---|---|
| `tunnelvision` | asks everything it needs |
| `tunnelvision install root@203.0.113.7` | sets up or updates the server |
| `tunnelvision link root@203.0.113.7` | shows the link and QR code again |
| `tunnelvision uninstall root@203.0.113.7` | removes everything except Docker |

Works on Windows, macOS and Linux (x64 and ARM64) with Node.js 18 or newer. The package contains the
native programs: nothing else is downloaded to your computer and no install scripts run.

There is also an app with windows and buttons for computers and phones:
[github.com/honorens/tunnelvision](https://github.com/honorens/tunnelvision)
