#!/bin/bash
# Double-click to install Helical Browser Desktop. It goes in /Applications (or ~/Applications if that is not writable).
cd "$(dirname "$0")" || exit 1
APP="Helical Browser Desktop.app"
[ -d "$APP" ] || { echo "Cannot find \"$APP\" next to this file."; read -r -p "Press Return to close."; exit 1; }
dest="${HELICAL_APPS_DIR:-/Applications}"
if [ ! -w "$dest" ]; then dest="$HOME/Applications"; fi
mkdir -p "$dest" || exit 1
case "$dest/$APP" in
  */Helical\ Browser\ Desktop.app) rm -rf "$dest/$APP" ;;
  *) echo "Unexpected destination: $dest/$APP"; exit 1 ;;
esac
cp -R "$APP" "$dest/" || { echo "Copy failed."; read -r -p "Press Return to close."; exit 1; }
xattr -dr com.apple.quarantine "$dest/$APP" 2>/dev/null || true
echo "Installed in $dest."
echo "If macOS says it cannot verify the app the first time: System Settings > Privacy & Security > Open Anyway (macOS 14 or older: right-click it in Finder and choose Open)."
if [ -z "$HELICAL_APPS_DIR" ]; then open "$dest/$APP"; fi
