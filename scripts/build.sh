#!/bin/sh
# Builds the release packages into dist/.  Usage: sh scripts/build.sh
set -eu
cd "$(dirname "$0")/.."
V="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/core/app.go)"
grep -q "version=\"$V.0\"" cmd/baldur/res/baldur.manifest || { echo "baldur.manifest has a different version than $V"; exit 1; }
rm -rf dist
S="dist/baldur-server-$V"
mkdir -p "$S" dist/win
export CGO_ENABLED=0
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$S/baldur" ./cmd/baldur
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/win/baldur.exe ./cmd/baldur
cp deploy/lxc/baldur.service deploy/lxc/guard.sh deploy/lxc/install.sh docs/INSTALL.md docs/INSTALL.pl.md CHANGELOG.md LICENSE THIRD-PARTY.md "$S/"
cp CHANGELOG.pl.md "$S/ZMIANY.md" # self-update in Baldur 3.x reads this name
cp LICENSE THIRD-PARTY.md dist/win/
tar -C dist --owner=root --group=root -czf "$S-linux-amd64.tar.gz" "baldur-server-$V"
(cd dist/win && zip -q "../baldur-$V-win64.zip" baldur.exe LICENSE THIRD-PARTY.md)
rm -rf "$S" dist/win
cd dist
sha256sum ./*.tar.gz ./*.zip | sed 's# \./# #' > SHA256SUMS
cat SHA256SUMS
