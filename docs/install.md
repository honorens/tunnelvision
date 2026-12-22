# Install

```text
            Which way is for me?

  I have a computer or a phone  ───▶  The app
  I have Node.js                ───▶  npx tunnelvision
  I like the terminal           ───▶  Command line app
  I am already on the server    ───▶  One command
```

All of them do the same: they install Docker, create your keys, start the tunnel, get a certificate and
show you the link.

## The app

| 1. Fill in | 2. Confirm | 3. Wait | 4. Scan |
|:---:|:---:|:---:|:---:|
| <img src="images/screens/form-phone.png" alt="Form" width="200"> | <img src="images/screens/confirm-phone.png" alt="Is this your server?" width="200"> | <img src="images/screens/work-phone.png" alt="Progress" width="200"> | <img src="images/screens/done-phone.png" alt="QR code" width="200"> |

| Field | What to enter |
|---|---|
| Server address | The IP address from your hosting provider, such as `203.0.113.7` |
| Password | The password of the server. On a computer, leave it empty if you use an SSH key |
| Domain | Your own name, such as `vpn.example.com`, or nothing |

**Is this your server?** appears once for every new server. If the hosting provider shows a
fingerprint, compare it. After that, the app refuses to talk to any other machine that pretends to be yours.

### First start

The downloads are not signed with a paid developer certificate, so the system asks once:

| System | What to press |
|---|---|
| Windows | **More info** → **Run anyway** |
| macOS | Open it once, then **System Settings → Privacy & Security → Open Anyway** |
| Linux | Unpack, then run `./tunnelvision-app` |
| Android | Allow your browser to install unknown apps |

To be sure that a file is genuine, compare it with `SHA256SUMS` of the
[release](https://github.com/honorens/tunnelvision/releases/latest).

### iPhone and iPad

Apple allows installation only through the App Store or with your own Apple account. With a Mac,
Xcode, [Go](https://go.dev/dl/) and [XcodeGen](https://github.com/yonaskolb/XcodeGen):

```sh
git clone https://github.com/honorens/tunnelvision && cd tunnelvision
make ios DEVELOPMENT_TEAM=<your team ID>
open ios/Tunnelvision.xcodeproj      # select your iPhone and press ▶
```

You do not need this to *use* the VPN on an iPhone: set the server up from any other device and scan the code.

## npx and npm

<img src="images/npx.svg" alt="Run npx tunnelvision, enter your server and password, wait, scan the code with the VPN app, connect" width="100%">

```sh
npx tunnelvision                  # run once, nothing stays installed
npm install -g tunnelvision       # or install it, then run: tunnelvision
```

Needs [Node.js](https://nodejs.org) 18 or newer on Windows, macOS or Linux. The package contains the
[command line app](#command-line-app): it downloads nothing else and runs no install scripts.
Update with `npm install -g tunnelvision@latest`.

## Command line app

Without Node.js, download `tunnelvision-cli-<system>-<processor>` from the
[latest release](https://github.com/honorens/tunnelvision/releases/latest). On macOS and Linux:

```sh
chmod +x tunnelvision-cli-*
./tunnelvision-cli-macos-arm64
```

| Command | What it does |
|---|---|
| `tunnelvision` | asks everything it needs |
| `tunnelvision install root@203.0.113.7` | sets up or updates the server |
| `tunnelvision link root@203.0.113.7` | shows the link and QR code again |
| `tunnelvision uninstall root@203.0.113.7` | removes everything except Docker |

`tunnelvision -h` lists the options. In scripts, pass the password in `TUNNELVISION_PASSWORD` and the
server identity with `-fingerprint`; only the link is written to standard output.

## One command

On the server:

```sh
curl -fsSL https://github.com/honorens/tunnelvision/releases/latest/download/install.sh | sudo bash
```

With your own domain, or later on:

```sh
sudo bash /opt/tunnelvision/install.sh --link            # show the link again
sudo bash /opt/tunnelvision/install.sh --new-link        # new keys, old links stop working
sudo bash /opt/tunnelvision/install.sh --uninstall       # remove everything except Docker
curl -fsSL https://github.com/honorens/tunnelvision/releases/latest/download/install.sh | sudo bash -s -- vpn.example.com
```

## Your own domain

At the company where you bought the domain, add one record:

```text
  Type   Name   Value
 ┌──────┬──────┬───────────────┐
 │  A   │ vpn  │ 203.0.113.7   │   vpn.example.com ──▶ your server
 └──────┴──────┴───────────────┘
```

Do not add an `AAAA` record. At Cloudflare, switch the orange cloud off.

## Update

Run the same setup again, in any of these ways. The link stays the same.
