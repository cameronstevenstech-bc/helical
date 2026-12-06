# Installing Helical Browser Desktop

There are two variants. Both do the same job and look alike; install either or both (they do not clash).

- **Browser build** (`Helical Browser Desktop`): a tiny program that opens the helix in your web browser.
- **Native build** (`Helical Browser Desktop (Native)`): its own window, no browser needed.

Nothing here needs administrator rights except the optional system-wide Linux installs. Your remembered settings are never removed when you uninstall.

## Windows

Run `Helical-Browser-Desktop-<version>-setup-x64.exe` (or `-Native-`), or the `arm64` one on an ARM PC. Say Yes, choose whether you want a Desktop shortcut, and it installs for your account only, adds a Start Menu entry, and appears in **Settings → Apps → Installed apps** where you can uninstall it.

Silent installs (for scripts): `setup.exe /S` (add `/desktop` for a Desktop shortcut, `/D=C:\Some\Folder` to choose the folder). Silent uninstall: `"%LOCALAPPDATA%\Programs\Helical Browser Desktop\setup.exe" /uninstall /S`.

Windows SmartScreen may warn about an unsigned program from an unknown publisher: choose *More info → Run anyway*.

## Linux

- **Debian, Ubuntu, Kubuntu, Mint, Pop!_OS:** `sudo apt install ./helical-browser-desktop_<version>_amd64.deb` (or the `-native` package). Remove with `sudo apt remove helical-browser-desktop` (or `helical-browser-desktop-native`). The program is `helical` (browser build) or `helical-native` (native build) and has an application-menu entry with its own icon.
- **Any other distribution:** unpack the `.tar.gz`, then `./install.sh` (for you, no root) or `sudo ./install.sh --system` (everyone). `./install.sh --uninstall` removes it again.

## macOS (browser build)

Unpack the zip for your Mac (Apple silicon = `arm64`, Intel = `amd64`) and double-click **Install Helical.command**. It copies the app to Applications. The installer and the app are not signed by Apple. The first time, macOS blocks it: open **System Settings → Privacy & Security**, scroll down to Security, click **Open Anyway** and confirm. On macOS 14 or older, right-click it and choose **Open** instead. Double-click **Uninstall Helical.command** to remove it.
