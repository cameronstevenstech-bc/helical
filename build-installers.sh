#!/usr/bin/env bash
# Builds the installers for both variants from the binaries already in dist/ (browser) and native/dist/ (native):
#   installers/windows  per-user setup programs (x64 and ARM64) that need no administrator rights
#   installers/linux    .deb packages and install.sh tarballs
#   installers/macos    drag-free installer folders for the browser variant
# Usage: ./build-installers.sh -v VERSION [-k]   (run ./build.sh -v VERSION and native/build.sh first)
#   Before packaging it runs ./vulncheck.sh (known-vulnerability check of the source and the finished binaries); a finding stops the release.
#   -k skips that check (say so in the release notes: the release then has NOT been checked).
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(pwd)
V=""; KV=0
while getopts "v:k" o; do case $o in v) V=$OPTARG ;; k) KV=1 ;; *) echo "usage: $0 -v VERSION [-k]" >&2; exit 2 ;; esac; done
[ -n "$V" ] || { echo "usage: $0 -v VERSION [-k]" >&2; exit 2; }
DEBV=${V//-/\~}   # Debian sorts 1.0.0~beta.1 before 1.0.0 (a hyphen would make it a later "revision")
for f in dist/helical-windows-amd64.exe dist/helical-linux-amd64 native/dist/helical-native-linux-amd64 native/dist/helical-native-windows-amd64.exe; do
  [ -f "$f" ] || { echo "missing $f - build the programs first" >&2; exit 1; }
done

if [ "$KV" = 1 ]; then echo "NOTE: vulnerability check SKIPPED (-k): this release has not been checked" >&2
else ./vulncheck.sh || { echo "stopping: fix the findings above, or run again with -k to package anyway" >&2; exit 1; }; fi

OUT="$ROOT/installers"
rm -rf "$OUT"; mkdir -p "$OUT/windows" "$OUT/linux" "$OUT/macos"
W=$(mktemp -d /tmp/helical-inst.XXXXXX)
case "$W" in /tmp/helical-inst.*) ;; *) echo "bad temp dir" >&2; exit 1 ;; esac
cleanup() { rm -f "$ROOT"/installer/payload/app.exe "$ROOT"/installer/payload/icon.ico; rm -rf -- "$W"; }
trap cleanup EXIT

# ---- icons: the program draws its own logo; packaging/icons holds it as PNGs (16-256 px). The Windows programs
# carry it inside them (rsrc_windows_*.syso, made by `go run ./packaging/winicon`; run that after changing the PNGs) ----
mkdir -p "$W/icons"
for n in 48 64 128 256; do
  [ -f "packaging/icons/$n.png" ] || { echo "missing packaging/icons/$n.png" >&2; exit 1; }
  cp "packaging/icons/$n.png" "$W/icons/$n.png"
done
if command -v convert >/dev/null; then
  convert "$W/icons/256.png" -define icon:auto-resize=256,128,64,48,32,16 "$W/icon.ico"
else
  echo "ImageMagick (convert) not found: Windows shortcuts will use the default program icon" >&2
fi

# ---- Windows: one setup program per variant and CPU ----
win() { # variant-name app-name exe-name app-id src-pattern setup-prefix
  local name=$1 exe=$2 id=$3 src=$4 prefix=$5
  for arch in amd64 arm64; do
    local bin=${src//@ARCH@/$arch}; [ -f "$bin" ] || { echo "skip $bin (not built)"; continue; }
    cp "$bin" installer/payload/app.exe
    if [ -f "$W/icon.ico" ]; then cp "$W/icon.ico" installer/payload/icon.ico; else rm -f installer/payload/icon.ico; fi
    local label=x64; [ "$arch" = arm64 ] && label=arm64
    (cd installer && GOFLAGS= CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath \
      -ldflags "-s -w -H=windowsgui -X 'main.appName=$name' -X 'main.appVersion=$V' -X 'main.exeName=$exe' -X 'main.appID=$id' -X 'main.dirName=$name'" \
      -o "$OUT/windows/$prefix-$V-setup-$label.exe" .)
    rm -f installer/payload/app.exe installer/payload/icon.ico
    echo "built $prefix-$V-setup-$label.exe"
  done
}
win "Helical Browser Desktop" helical.exe HelicalBrowserDesktop "dist/helical-windows-@ARCH@.exe" Helical-Browser-Desktop
win "Helical Browser Desktop (Native)" helical-native.exe HelicalBrowserDesktopNative "native/dist/helical-native-windows-@ARCH@.exe" Helical-Browser-Desktop-Native

# ---- Linux: .deb and install.sh tarball per variant and CPU ----
deb() { # package bin-src bin-name arch name id exec-args wmclass depends recommends
  local pkg=$1 src=$2 bin=$3 arch=$4 name=$5 id=$6 args=$7 wm=$8 deps=$9 rec=${10}
  local s="$W/deb-$pkg-$arch"; rm -rf "$s"
  mkdir -p "$s/DEBIAN" "$s/usr/bin" "$s/usr/share/applications" "$s/usr/share/doc/$pkg"
  install -m 755 "$src" "$s/usr/bin/$bin"
  for n in 48 64 128 256; do mkdir -p "$s/usr/share/icons/hicolor/${n}x${n}/apps"; install -m 644 "$W/icons/$n.png" "$s/usr/share/icons/hicolor/${n}x${n}/apps/$id.png"; done
  {
    echo "[Desktop Entry]"; echo "Type=Application"; echo "Name=$name"; echo "Comment=Browse folders as a 3D helix"
    echo "Exec=$bin${args:+ $args}"; echo "Icon=$id"; echo "Terminal=false"; echo "Categories=Utility;FileTools;System;"
    [ -n "$wm" ] && echo "StartupWMClass=$wm"
  } > "$s/usr/share/applications/$id.desktop"
  chmod 644 "$s/usr/share/applications/$id.desktop"
  printf 'Helical Browser Desktop\nCopyright (C) csTechnologies (https://www.cstevens.ca)\n\nFree to use. It comes with no warranty.\n' > "$s/usr/share/doc/$pkg/copyright"
  local kb; kb=$(du -sk "$s" | cut -f1)
  {
    echo "Package: $pkg"; echo "Version: $DEBV"; echo "Section: utils"; echo "Priority: optional"; echo "Architecture: $arch"
    echo "Maintainer: Cameron <camerons@live.ca>"; echo "Installed-Size: $kb"
    [ -n "$deps" ] && echo "Depends: $deps"
    [ -n "$rec" ] && echo "Recommends: $rec"
    echo "Homepage: https://www.cstevens.ca"
    echo "Description: $name - browse folders as a 3D helix"
    echo " A quick, visual file browser that draws the current folder as a rotating helix,"
    echo " with a details panel, previews, statistics, checksums and copy/paste."
  } > "$s/DEBIAN/control"
  dpkg-deb --root-owner-group -Zxz --build "$s" "$OUT/linux/${pkg}_${DEBV}_${arch}.deb" >/dev/null
  echo "built ${pkg}_${DEBV}_${arch}.deb"
}
tarball() { # dirname bin-src bin-name name id exec-args wmclass
  local d=$1 src=$2 bin=$3 name=$4 id=$5 args=$6 wm=$7
  local s="$W/tar/$d"; rm -rf "$s"; mkdir -p "$s/icons"
  install -m 755 "$src" "$s/$bin"
  cp "$W"/icons/*.png "$s/icons/"
  sed -e "s|@NAME@|$name|g" -e "s|@ID@|$id|g" -e "s|@BIN@|$bin|g" -e "s|@ARGS@|$args|g" -e "s|@WMCLASS@|$wm|g" packaging/linux-install.sh > "$s/install.sh"
  chmod 755 "$s/install.sh"
  cp packaging/INSTALLING.md "$s/INSTALLING.md"
  tar -C "$W/tar" --owner=0 --group=0 -czf "$OUT/linux/$d.tar.gz" "$d"
  echo "built $d.tar.gz"
}
NATIVE_DEPS="libc6, libx11-6, libasound2t64 | libasound2"
NATIVE_REC="libgl1, libxcursor1, libxi6, libxinerama1, libxrandr2, libxxf86vm1, xclip | xsel | wl-clipboard, poppler-utils"
for arch in amd64 arm64; do
  [ -f "dist/helical-linux-$arch" ] || continue
  deb helical-browser-desktop "dist/helical-linux-$arch" helical "$arch" "Helical Browser Desktop" helical-browser-desktop "" "" "" "xdg-utils, poppler-utils"
  tarball "helical-browser-desktop-$V-linux-$arch" "dist/helical-linux-$arch" helical "Helical Browser Desktop" helical-browser-desktop "" ""
done
deb helical-browser-desktop-native native/dist/helical-native-linux-amd64 helical-native amd64 "Helical Browser Desktop (Native)" helical-browser-desktop-native "-no-launcher" helical-browser-desktop-native "$NATIVE_DEPS" "$NATIVE_REC"
tarball "helical-browser-desktop-native-$V-linux-amd64" native/dist/helical-native-linux-amd64 helical-native "Helical Browser Desktop (Native)" helical-browser-desktop-native "-no-launcher" helical-browser-desktop-native

# ---- macOS (browser variant): an installer folder with the app and a double-click installer ----
for arch in amd64 arm64; do
  z="dist/helical-macos-$arch-app.zip"; [ -f "$z" ] || continue
  d="Helical-Browser-Desktop-$V-macos-$arch"; mkdir -p "$W/mac/$d"
  unzip -q "$z" -d "$W/mac/$d"
  cp packaging/macos-install.command "$W/mac/$d/Install Helical.command"
  cp packaging/macos-uninstall.command "$W/mac/$d/Uninstall Helical.command"
  chmod +x "$W/mac/$d/Install Helical.command" "$W/mac/$d/Uninstall Helical.command" "$W/mac/$d/Helical Browser Desktop.app/Contents/MacOS/helical"
  cp packaging/INSTALLING.md "$W/mac/$d/INSTALLING.md"
  (cd "$W/mac" && zip -qry "$OUT/macos/$d-installer.zip" "$d")
  echo "built $d-installer.zip"
done

for d in windows linux macos; do [ -n "$(ls -A "$OUT/$d")" ] && (cd "$OUT/$d" && sha256sum * > SHA256SUMS); done # macOS is empty when its zips are left out
echo "done: $OUT"
