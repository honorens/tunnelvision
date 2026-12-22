#!/usr/bin/env bash
# Builds release files into dist/:  scripts/package.sh cli|npm|macos|windows|linux|android
#
# Environment: MACOS_IDENTITY=<codesign identity, default ad-hoc>
#              ANDROID_KEYSTORE=<file> and GOGIO_SIGNPASS=<password> (default: the debug key)
set -Eeuo pipefail
cd "$(dirname "$0")/.."
VERSION=$(<VERSION)
APP_ID=io.github.honorens.tunnelvision
LDFLAGS='-s -w'
# Android and Windows need a number that grows with every release: 1.2.3 -> 10203.
IFS=. read -r MAJOR MINOR PATCH <<<"$VERSION"
FULL_VERSION="$VERSION.$((MAJOR * 10000 + MINOR * 100 + PATCH))"
mkdir -p dist
TMP=$(mktemp -d); trap 'rm -rf "$TMP" cmd/tunnelvision-app/*.syso dist/*.idsig' EXIT
gogio() { go tool gogio -appid "$APP_ID" -version "$FULL_VERSION" -name Tunnelvision -ldflags "$LDFLAGS" "$@" ./cmd/tunnelvision-app; }

case "${1:-}" in
  cli)
    for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
      os=${target%/*} arch=${target#*/} exe=''
      [[ $os != windows ]] || exe=.exe
      CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDFLAGS" \
        -o "dist/tunnelvision-cli-${os/darwin/macos}-$arch$exe" ./cmd/tunnelvision
    done
    go run ./cmd/tunnelvision bundle dist/tunnelvision-server.tar.gz
    cp install.sh dist/install.sh
    ;;
  npm) # after "cli": wraps those programs into one package
    package="$TMP/npm"
    cp -R npm "$package"
    cp dist/tunnelvision-cli-* "$package/bin/"
    chmod 755 "$package"/bin/*
    cp LICENSE "$package/"
    (cd "$package" && npm pkg set version="$VERSION")
    npm pack --silent --pack-destination dist "$package"
    ;;
  macos)
    gogio -target macos -arch arm64,amd64 -o "$TMP/Tunnelvision.app"
    app="$TMP/universal/Tunnelvision.app"
    mkdir -p "$TMP/universal"
    cp -R "$TMP/Tunnelvision.app/Tunnelvision_arm64.app" "$app"
    exe="$app/Contents/MacOS/$(ls "$app/Contents/MacOS")"
    lipo -create -output "$exe" "$TMP"/Tunnelvision.app/*/Contents/MacOS/*
    codesign --force --options runtime --sign "${MACOS_IDENTITY:--}" "$app"
    codesign --verify --strict "$app"
    ditto -c -k --keepParent "$app" dist/Tunnelvision-macos.zip
    ;;
  windows)
    for arch in amd64 arm64; do gogio -target windows -arch "$arch" -minsdk 10 -o "dist/Tunnelvision-windows-$arch.exe"; done
    ;;
  linux)
    arch=$(go env GOARCH) name="Tunnelvision-linux-$(go env GOARCH)"
    mkdir -p "$TMP/$name"
    go build -trimpath -ldflags "$LDFLAGS" -o "$TMP/$name/tunnelvision-app" ./cmd/tunnelvision-app
    cp cmd/tunnelvision-app/appicon.png "$TMP/$name/tunnelvision.png"
    cp LICENSE "$TMP/$name/"
    tar -czf "dist/$name.tar.gz" -C "$TMP" "$name"
    ;;
  android)
    sign=()
    [[ -z "${ANDROID_KEYSTORE:-}" ]] || sign=(-signkey "$ANDROID_KEYSTORE")
    gogio -target android -arch arm64,arm,amd64 -minsdk 24 -targetsdk 36 ${sign[@]+"${sign[@]}"} -o dist/Tunnelvision-android.apk
    ;;
  *) sed -n '2,5p' "$0"; exit 1 ;;
esac
