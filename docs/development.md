# Development

```text
 install.sh ─ setup.sh ─ compose.yaml ─ caddy/ ─ guard/     runs on the server
      ▲
      │ embedded by embed.go
 internal/deploy     SSH, host keys, DNS check, progress    shared engine
      ▲        ▲
 cmd/tunnelvision   internal/gui ◀─ cmd/tunnelvision-app ◀─ ios/
 command line       native window, drawn with Gio            Xcode host
```

The GUI is plain Go drawn on the GPU by [Gio](https://gioui.org): no web view, no Electron.

| Command | What it does |
|---|---|
| `make lint` | gofmt, go vet, staticcheck, shellcheck, actionlint |
| `make test` | unit tests; every screen is rendered |
| `make e2e` | Docker tests: all server modes, then a full installation over SSH on an empty Ubuntu |
| `make app` | run the graphical app |
| `make screenshots` | render the images in `docs/images/screens` |
| `make package-<target>` | release files in `dist/`: `cli`, `npm` (after `cli`), `macos`, `windows`, `linux`, `android` |
| `make ios` | generate the Xcode project; its scheme contains a UI test for a connected device |

Linux needs the packages in `.github/linux-packages.txt`; Android needs `ANDROID_HOME` with an NDK.

## Tests without a VPS

- `test/e2e.sh [tls|reality|proxy]` starts the generated configuration with an internal CA and an Xray
  client built from the link. It checks the tunnel, the 404 decoy, blocked destinations and the guard.
- `test/install.sh` turns a systemd container into a "server" and drives the CLI against it: Docker
  installation, update, new link, a sudo user, removal, and the one-line command.
- `test/npm.sh` installs the packed npm package globally and with `npx`.

## Release

1. Set the version in `VERSION` and commit it to `main`.
2. `git tag v$(cat VERSION) && git push origin main --tags`

- `apps.yml` tests and builds every app, on `main` and in pull requests.
- `release.yml` does the same for a tag, then publishes the GitHub release and the npm package. npm
  accepts it as a [trusted publisher](https://docs.npmjs.com/trusted-publishers): package settings →
  *Trusted publisher* → GitHub Actions, `honorens` / `tunnelvision` / `release.yml`. No token is stored.
- `image.yml` resolves the latest Xray release, runs the end-to-end test and pushes both images on
  `main`, on `v*` tags and weekly. Tags: `latest`, `xray-<version>`, `<semver>`, `sha-<commit>`.
- `blocklist.yml` refreshes `guard/scanners.txt` daily through a pull request.
- Dependabot keeps actions, Go modules and base images current.

Android updates install over the old version only if every release is signed with the same key. Store it
in the repository secrets `ANDROID_KEYSTORE_BASE64` and `ANDROID_KEYSTORE_PASSWORD`; without them the
APK is signed with a temporary key.
