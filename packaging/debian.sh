#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=0.1.0~dev8
engine_root=${BACA_ENGINE_ROOT:-.build/engines}
pdf="$engine_root/pdfcraft-cli-0.23.2-linux-x86_64"
word="$engine_root/wordcraft"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{DEBIAN,usr/bin,usr/lib/baca/engines,usr/share/doc/baca/pdfcraft,usr/share/doc/baca/wordcraft,usr/share/applications,usr/share/icons/hicolor/scalable/apps} dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$work/usr/lib/baca/baca" ./cmd/baca
ln -s ../lib/baca/baca "$work/usr/bin/baca"
install -m755 "$pdf/pdfcraft-cli" "$work/usr/lib/baca/engines/pdfcraft-cli"
install -m755 "$word/usr/bin/wordcraft-cli" "$work/usr/lib/baca/engines/wordcraft-cli"
cp "$pdf"/LICENSE* "$pdf"/OFL* "$pdf"/NOTICE "$pdf"/ATTRIBUTION.md "$work/usr/share/doc/baca/pdfcraft/"
cp -r "$pdf/licenses" "$work/usr/share/doc/baca/pdfcraft/"
cp "$word"/usr/share/doc/wordcraft/* "$work/usr/share/doc/baca/wordcraft/"
cp -r licenses "$work/usr/share/doc/baca/"
cp README.md docs/VALIDATION.md docs/PERFORMANCE.md internal/app/fonts/OFL.txt "$work/usr/share/doc/baca/"
install -m644 packaging/baca.desktop "$work/usr/share/applications/baca.desktop"
install -m644 packaging/baca.svg "$work/usr/share/icons/hicolor/scalable/apps/baca.svg"
cat >"$work/DEBIAN/control" <<CONTROL
Package: baca
Version: $version
Section: office
Priority: optional
Architecture: amd64
Maintainer: Baca contributors <noreply@github.com>
Depends: libc6 (>= 2.35), libgcc-s1, libgtk-3-0t64 | libgtk-3-0, libepoxy0, libharfbuzz0b, libx11-6, libxkbcommon0, libfontconfig1, libgl1, libegl1, fonts-dejavu-core, util-linux, poppler-utils
Recommends: xdg-desktop-portal
Installed-Size: $(du -sk "$work/usr" | cut -f1)
Description: Native offline document and ebook reader
 Baca combines MyGo, PdfCraft and WordCraft with a local EPUB and CBZ reader.
CONTROL
dpkg-deb -Zzstd -z3 --root-owner-group --build "$work" "dist/baca_${version}_amd64.deb"
sha256sum "dist/baca_${version}_amd64.deb" >dist/SHA256SUMS.txt
