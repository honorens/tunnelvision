#!/usr/bin/env bash
# Installs the packed npm package like a user would and runs it.
#   test/npm.sh [package.tgz]     default: the file in dist/ from "make package-cli package-npm"
set -Eeuo pipefail
cd "$(dirname "$0")/.."
VERSION=$(<VERSION)
PACKAGE=$(cd "$(dirname "${1:-dist/x}")" && pwd)/tunnelvision-$VERSION.tgz
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
fail() { echo "FAIL $1"; exit 1; }
cd "$T"
cp "$PACKAGE" package.tgz   # a relative name also works in the Bash of Windows
npm install --silent --global --prefix "$T/global" ./package.tgz
PATH="$T/global/bin:$T/global:$PATH"
[[ $(tunnelvision version) == "$VERSION" ]] || fail 'npm install -g'
echo 'PASS npm install -g'
[[ $(npx --yes --package ./package.tgz -- tunnelvision version) == "$VERSION" ]] || fail 'npx'
echo 'PASS npx'
if tunnelvision install not/a/server 2>/dev/null; then fail 'the exit code is lost'; fi
echo 'PASS errors reach the shell'
