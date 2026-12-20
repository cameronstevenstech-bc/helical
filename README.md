# Helical Browser Desktop (`helical`)

A local file browser that shows the current folder as a 3D **helix**. Folders and files sit on a coil
wound around a vertical trunk, and the coil spins as you scroll. Click a folder to enter it; click a file to open it
with the OS default app. One Go binary, standard library only, no cgo, no external web requests (works offline).
It runs as a **standalone desktop app** on Linux, Windows and macOS: no installer, runtime or server to set up.

> **Status: release candidate for 1.0.** AI-generated code (built with Claude by csTechnologies). It is an independent personal project, provided as is; review it before relying on it. Planned next (servers over SFTP and FTPS, duplicate detection, and more) is in [`ROADMAP.md`](ROADMAP.md).

## See it in action

[![Helical Browser Desktop: brief tour](https://i.ytimg.com/vi/2PTZAUwI3I8/hqdefault.jpg)](https://youtu.be/2PTZAUwI3I8) [![Helical Browser Desktop: full tour](https://i.ytimg.com/vi/gZ7YTDZyekI/hqdefault.jpg)](https://youtu.be/gZ7YTDZyekI)

- [Brief tour](https://youtu.be/2PTZAUwI3I8)
- [Full tour](https://youtu.be/gZ7YTDZyekI)
- [YouTube Short](https://youtube.com/shorts/rI_poArw-Co)

The videos show 1.0.0-rc.1, which looks and works the same as the current release.

## Download

Get the latest release from the [Releases page](../../releases/latest). Choose the installer zip for your system (Windows, macOS or Linux); `packaging/INSTALLING.md` explains each one. It is free, MIT-licensed, works offline and sends nothing anywhere.

Windows and macOS builds are not code-signed, so those systems will show a warning the first time. Every release lists checksums and a build-provenance proof so you can check the files. To build it yourself, see **Build** below and `CONTRIBUTING.md`. Found a problem? [Open an issue](../../issues/new/choose). Security problems: see `SECURITY.md`.

## Native version (no browser needed)

`native/` contains a second, separate build that draws the UI in its own window instead of using a browser.
See `native/README.md`. It trades the "standard library only" rule for one third-party library (Ebitengine).

## Build

Requires Go 1.22+.

```sh
./build.sh -v 1.0.0-rc.2        # bash: -v version, -s skips tests
pwsh ./build.ps1 -Version 1.0.0-rc.2 [-SkipTests]   # PowerShell 7, any OS
```

Both run `go vet` and `go test`, then for windows/linux/darwin × amd64/arm64 run `go vet` for that target and
`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=…"` into `dist/helical-<os>-<arch>[.exe]`, and write
`dist/SHA256SUMS`. `build.sh` also wraps each macOS binary in an `.app` bundle zip
(`dist/helical-macos-<arch>-app.zip`; needs `zip`). Environment variables the scripts change are restored. Android is out of scope.

## Run (standalone)

Double-click it (or run it from a terminal). It starts a local server on 127.0.0.1 and opens its own **app window**
(no tabs or address bar) using a Chromium-based browser that is already on the machine: Edge (included with Windows),
Chrome, Chromium, Brave or Vivaldi. The window runs in a throw-away browser profile, never your own browsing session,
and **closing the window quits the program**. If no Chromium-based browser is found it falls back to a tab in the
default browser; use the **Quit** button (top right) to stop it in that case.

| Platform | Double-click launch |
|---|---|
| Windows | run `helical-windows-<arch>.exe`; the console window hides itself when started from Explorer |
| macOS | unzip `helical-macos-<arch>-app.zip` and open `Helical Browser Desktop.app` (no Dock icon of its own, no Terminal). Unsigned: the first time, macOS blocks it; open System Settings → Privacy & Security, click Open Anyway and confirm (macOS 14 or older: right-click → Open), or `xattr -dr com.apple.quarantine "Helical Browser Desktop.app"` |
| Linux | run the binary, or copy `packaging/helical.desktop` to `~/.local/share/applications/` with `helical` on your `PATH` |

Command line:

```sh
./dist/helical-linux-amd64 -path ~/Documents
```

| Flag | Meaning |
|---|---|
| `-path` | start folder (default: home directory) |
| `-port` | port on 127.0.0.1 (default 0 = any free port) |
| `-no-window` | open a tab in the default browser instead of the standalone app window |
| `-no-browser` | open nothing; just print the URL |
| `-max` | maximum entries per listing (default 20000; the UI says when truncated). Overrides the Settings choice for that run |
| `-allow-exec` | allow opening risky file types (see Security) |
| `-version` | print version and `GOOS/GOARCH` |

## Controls

- **Wheel** scrolls with easing and snaps to the nearest item after 160 ms. It is speed-sensitive: scroll slowly and each notch moves one item gently; scroll fast and it speeds up (up to about one and a half times as far per notch). A trackpad glide stays proportional. **Vertical drag** also scrolls (a move under 4 px is a click).
- **Click** an item that is not at the front to bring it to the front; **click the front item** to enter/open it. **Right-click** opens a menu of the actions for an item, each with its key (Open, Show in folder, Select, Copy, Cut, Paste, Rename, Delete, New folder, New file). In the native build from 1.1.0-beta.2 the menu opens on the item you right-clicked, without spinning the helix, and on empty space it is the folder's menu; Settings → Mouse switches back to the 1.0 way (the item comes to the front first). The browser build keeps the 1.0 way. **Mouse button 4** goes up.
- Keys: `↑ ↓ j k`, `PgUp/PgDn` (±10), `Home/End`, `Enter` (acts on the target item, not the one still animating),
  `Backspace`, `Alt+←` or `Alt+↑` (up), `~` (home), `/` (filter), `?` (About), `,` or `Ctrl+,` (Settings), `Esc` (close preview / clear filter), `Space` (play/pause audio; in the file list it selects; in the native build from 1.1.0-beta.3, `Space` selects or unselects any item and `Shift+Space` plays or pauses music), `Insert` (select and move on), keypad `+` / `-` (select / unselect, one way each), `Ctrl+Home` (home folder), `F2` (rename), `F5` (native build from 1.1.0-beta.3: refresh the open folder and its folder counts), `Ctrl+↑/↓` (move without selecting), `Shift+F10` or the Menu key (the right-click menu, from the keyboard), `F9` (show or hide the File actions slide-out), `F1` (show or hide the help slide-out: a short list of these shortcuts), `P` (document preview tab; in the native build from 1.1.0-beta.3 also `Ctrl+P`, preview on or off whatever is in front, and `F11`, full screen), any letter (jump to the next item starting with it).
- Each folder's scroll position is remembered while you move around. Going up focuses the folder you came from.
- Header: Up, Home (`~`), breadcrumb, Filter button (opens a slide-down bar), **Colour: Type | Size | Age** (remembered in `localStorage`), **Hidden** checkbox.
- The detail panel shows the focused item plus breakdowns of the current folder. Below 900 px wide (a small window, or 200% zoom on a small screen) there is no room beside the helix, so a **Details** button in the header opens it over the helix.

## Browsing archives

Archive files open like folders: click one, press Enter, or use its **Browse** button, and the helix shows what is inside. The breadcrumb reads `…/photos.zip › 2024`, and Up / Backspace step back out. Supported: **zip, tar, tar.gz / tgz, tar.bz2 / tbz2, and single-file gz / bz2**. All of it uses Go's standard library, so no new dependencies were added and the project stays fully open source. DOCX, XLSX, ODT and the like are zip files too, but are left as documents.

- Inside an archive everything works as usual: previews (documents, PDF, images, audio), Page | Text, Copy text, the statistics and the colour modes.
- Nothing is unpacked up front. Only the file list is read. When you preview or **Open** a file, just that file is extracted to a private temporary folder (hash-named; file names from the archive are never used as paths) and deleted when the program quits. The temporary cache is capped at 1 GB, a single file at 512 MB, and a listing at 100,000 entries.
- **Show in folder** on a file inside an archive reveals the archive itself. Files that can run code (exe, sh, jar …) are still refused by Open, as everywhere else.
- Password-protected zip members are listed but cannot be previewed or opened ("password protected"). Archives inside archives, 7z, rar and xz are not supported (they would need third-party code).
- Members whose names try to climb out of the archive (`../x`) are not listed. Decompression bombs are limited by the size caps above and a scan limit for compressed tar files (2 GB read, 20 s).
- Very large compressed tar files (`.tar.gz`) have to be read through once to list them, so they can take a few seconds to open.

## Servers (SFTP, FTPS)

In the **native build** from 1.1.0-beta.1 (see `native/README.md`); the browser build had a preview of it in 1.1.0-alpha.2, which is not released. **Servers** (next to the ~ button) connects to another computer over SFTP, the file part of SSH: a Raspberry Pi, a Linux machine, a NAS or a web host that offers SSH. Its folders then open on the helix like any other, with `sftp://name/path` in the path bar.

- **Connecting.** The list shows the hosts in your `~/.ssh/config` and servers you have used before. Or type one: `raspberrypi.local`, `pi@raspberrypi.local`, `me@example.org:2222`. Your `~/.ssh/config` is read for `HostName`, `User`, `Port` and `IdentityFile` (`Match` blocks and `Include` are not read).
- **Logging in.** Your SSH keys and a running ssh-agent are tried first. If the server wants a password, Helical asks for it. The password is kept in memory only, until you quit or press **Disconnect**, and is never written anywhere.
- **The fingerprint.** The first time you connect to a server, Helical shows its fingerprint and asks whether to trust it. On the server, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` shows the same one. Trusted servers are remembered in Helical's own `known_hosts` (in its settings folder, for example `~/.config/helical/known_hosts`). Servers already in your `~/.ssh/known_hosts` are recognised without asking; that file is read, never changed. If a server later shows a different fingerprint, Helical refuses to connect and says which file holds the old one.
- **What works on a server:** browse, preview, Open (a temporary copy is fetched first), Copy and Paste in both directions and between servers, Rename (F2), New folder, New file, and Delete (asks first, removes links rather than what they point to). Uploads are written to a hidden temporary name, checked for size and only then renamed into place; nothing is overwritten.
- **Not on a server yet:** Move (Cut + Paste), Send to Zip, Flatten, playlists, folder sizes and Show in folder. Copy, then Delete the originals, does what Move would.
- **Raspberry Pi:** SSH is off by default on Raspberry Pi OS (turn it on with `sudo raspi-config`, Interface Options, SSH). A `.local` name relies on your network's mDNS; on Linux Helical asks the system resolver (`getent`) when Go's own lookup cannot find it. If the name still is not found, use the Pi's IP address (`hostname -I` on the Pi).
- **FTPS** (native build, from 1.1.0-beta.3): FTP with encryption, with an account or anonymously, for NAS boxes, web hosts and public file servers. The server's certificate is always checked; one that fails the check is refused. Plain FTP is not supported. Details in `native/README.md`.

## Installers

`build-installers.sh -v VERSION` (run after `build.sh` and the native build) makes real installers for both variants, in `installers/`:

Before packaging, `build-installers.sh` runs `vulncheck.sh` (Go's govulncheck on the source and the finished binaries) and stops on a finding; `-k` skips it. Install it once with `go install golang.org/x/vuln/cmd/govulncheck@latest`.

- **Windows:** `Helical-Browser-Desktop-<version>-setup-x64.exe` / `-arm64.exe` and the same for `...-Native-...`. A small Go program (no extra tools needed to build it) with the application inside. It installs for the current user only (no administrator rights), in `%LOCALAPPDATA%\Programs`, adds a Start Menu entry (and optionally a Desktop shortcut) and an entry in *Settings, Apps, Installed apps* to uninstall it. `/S` installs silently, `/desktop` adds the Desktop shortcut, `/D=folder` chooses the folder, `setup.exe /uninstall` removes it (your settings are kept). It is not code-signed, so SmartScreen may warn.
- **Linux:** a `.deb` per variant (`helical-browser-desktop` for amd64 and arm64, `helical-browser-desktop-native` for amd64) with the program, application-menu entry and icon, plus a `.tar.gz` per variant with `install.sh` (per user, or `--system`; `--uninstall` removes it) for other distributions.
- **macOS (browser variant):** a zip per CPU with the app and a double-click `Install Helical.command` / `Uninstall Helical.command`. A signed `.pkg` or `.dmg` needs a Mac to build, so these are not offered.
- `packaging/INSTALLING.md` explains each one. The Windows installer's logic has unit tests (`installer/`), but it needs a real Windows machine to try end to end.

## Previews (audio, images, documents)

Select a file and the detail panel offers a preview. Nothing is uploaded anywhere; the files are read from disk by the local server.

- **Audio** (`mp3 wav ogg oga opus flac m4a aac weba`): a small player pinned to the bottom of the details panel (it stays put while the details scroll) with *back to start*, *play/pause*, *stop*, a seek bar and the elapsed time. `Space` toggles play/pause (in the native build from 1.1.0-beta.3, `Shift+Space`). Whether a format plays depends on the browser (WMA does not in Chromium; the panel says so and *Open* still works).
- **Images** (`png jpg jpeg gif webp bmp svg avif ico`): a thumbnail in the panel. HEIC and TIFF are not shown (Chromium cannot decode them).
- **Documents** (`docx odt rtf md markdown txt log` (plus spreadsheets and slides, below)) and **PDF**: a small tab (◂, pointing the way the preview will slide) appears on the details panel's left edge. Click it (or press `P`) and the preview slides out from behind the panel, shown as a white page; the tab stays exactly where it is, so the mouse never has to move, and flips to ▸ (click again to slide the preview back). While it is open it follows your selection (cross-fading from document to document) and closes by itself on files it can't preview. `Esc`, `P`, the ✕ or the tab close it. Whether you left it open is remembered between files and runs. It overlaps the right side of the helix. The tab is small and always kept on screen, even in short or narrow windows (below 900 px the details panel is hidden but the tab and preview still work from the window's right edge).
- **Spreadsheets and slides** (`csv tsv xlsx xlsm ods` and `pptx odp`): spreadsheets are shown as grids, every visible sheet stacked one after another under its name (not as tabs); the first 200 rows and 30 columns of each sheet are shown, with a note when there is more. Dates and number formats are applied; formulas are not recalculated, so the last values saved in the file are shown. Slides are shown as an outline: for each slide its title, its text (bullet levels kept), tables and speaker notes. Pictures, charts and shapes are not drawn. Text mode gives tab-separated cells and plain slide text for **Copy text**. All of this also works for files inside archives. Legacy `.xls` and `.ppt` are not supported. Standard library only; no new dependencies.
- **Images:** the thumbnail in the details panel fits the panel (like the audio player); click it and the image slides out in the same white-page preview.
- **The tab only appears when a preview will show:** it is hidden for oversized files (documents 20 MB, images 64 MB) and for files whose preview failed to load (a short message appears instead).
- **Page | Text:** documents and PDFs have a switch in the preview header. Text mode shows plain text with a **Copy text** button (clipboard API with a fallback). PDF text uses `pdftotext` (poppler) when installed on the machine running the server; otherwise the switch is hidden for PDFs. It is called as a separate program, nothing is bundled.
- **More details above / below:** when the details panel has more than fits, a small dim handle (▾) appears at the bottom, and once you have scrolled, a matching ▴ at the top. Click to scroll.
- **Footer:** a bar along the bottom has the key hints on the left and "Built with Claude by csTechnologies" on the right. The helix fades out before the banner and the bar.
- **Helix line:** the coil is drawn in depth order with the icons, so nearer icons sit on top of it; the line is 75% opaque, thicker, with a soft glow.
- **PDF** is shown by the browser's own PDF viewer (so it is not on the white page styling). If the browser has no built-in viewer (for example a stripped-down headless build) the drawer stays blank; use *Open*.

How documents are read: the Go server converts DOCX, ODT, RTF and Markdown to a small JSON model (headings, paragraphs, bold/italic/underline/strike, code, lists, tables, quotes) using only the standard library, so no new dependencies were added. It is a *text preview*, not a layout engine: images, charts, text boxes, footnotes, headers and footers are replaced by a marker or left out, and the drawer says when that happened. Links are shown but not clickable. The legacy binary `.doc` format is not supported.

Limits: 20 MB per file, 8,000 blocks, 3 million characters; a zip part may expand to at most 40 MB and a package may hold at most 20,000 entries (zip-bomb guard). Anything larger is truncated with a notice, or refused with a message.

Security of the preview endpoints:

- `/api/doc` uses the normal header token. `/api/file` additionally accepts the token as `?t=` because `<audio>`, `<img>` and `<iframe>` cannot send headers. It is accepted on that one path only, `Referrer-Policy: no-referrer` stops it leaking, and the URL is same-origin and needs the matching `Host`.
- Only regular files with a known preview extension are served. Responses are `nosniff`; non-PDF files get `Content-Security-Policy: default-src 'none'; sandbox`. PDFs get `frame-ancestors 'self'` only, because Chromium's PDF viewer does not run in a sandboxed context.
- Document text reaches the DOM through `textContent` only. Only `http`, `https` and `mailto` links are kept, and they are never followed. Parser panics are caught and reported as "could not be read".
- Like the rest of the tool, previews read anything the current user can read.

## Tall windows and the ends of the helix

- **Turned-on-its-side monitors:** when a folder is short for the window (for example 15 items in a very tall window), the helix is spread over the whole height and winds more times, with the coil's tightness unchanged. The front item always stays in the middle of the window, with the ends of a short list simply extending toward the top and bottom.
- **Soft ends:** the last 7 items at each end of the list, and the coil between them, fade out progressively, so the helix dissolves instead of stopping. Items near the front are never dimmed, so the front item stays solid even when it is the first or last one.

## Music keeps playing (play-persist)

- A song you start keeps playing while you scroll to files that are not music, go up a folder, or move around. The player stays pinned at the bottom of the details panel for as long as it is playing (or paused part-way), and shows the song's name with a ♪ when another file is in focus. Stop (or letting it end) lets it go.
- A small blue **LED** in the player (hover text: *play-persist*) controls what happens when you scroll to **another song in the same folder** while one is playing: lit, that song takes over after a moment of rest (so scrolling past songs does not start each one); dark, the current song carries on. Click it to switch. Arriving on a song by changing folder never switches. The setting is remembered.
- With the LED dark and a different song in focus, stop the current one to get that song's own player.

## Home, busy ring and the filter bar

- **Home:** the `~` button next to Up, or the `~` key, jumps to your home folder straight away, even while the current folder is still being counted (counting stops at once).
- **Busy ring:** a small spinning ring appears after the "14 folders · …" line while the app is loading a folder, counting subfolders, copying, or calculating a checksum. It only shows after a moment, so quick work does not flicker.
- **Filter bar:** the filter no longer sits in the banner. Click **Filter** (or press `/`) and a bar slides down from under the banner; `Esc`, the **×**, or the button again clears the filter and slides it away.
- Native build: mouse clicks were offset on displays with a scale other than 100% (the farther right, the worse, which hit the old Filter box first). Fixed.

## Checksums

For any file, File Details has a **Checksum** row with **MD5**, **SHA-1**, **SHA-256** and **SHA-512** buttons. Nothing is read until you click one. **Click** shows the checksum; **Shift-click** or **right-click** copies it to the clipboard (calculating it first if needed). Results are remembered while the file is unchanged. Large files take a moment and moving to another file stops the calculation. (SHA-1024 does not exist as a standard; SHA-512 is the longest in the SHA-2 family.) On Linux, copying needs `xclip`, `xsel` or `wl-clipboard` in the native build; the browser build uses the browser's clipboard.

## Selecting, copying and new folders

**New folder**, **New file**, **Rename**, **Cut**, **Copy**, **Paste**, **to Zip**, **Move**, **Playlist** and **Flatten** live in a small bar that hides at the left edge, just under the "14 folders · ..." line. Click the discreet tab there to slide the bar out, and click it again to hide it. It stays where you leave it.

- **Select list:** a plain click still opens an item. The **Select** button, to the right of *Show in folder* in the details panel, adds the front item to the list (the button then reads *Unselect*). **Shift-click** on an item does the same without opening it. As soon as the list has something in it, it replaces everything from *Files by type* down in the details panel and grows below the item's details: name, folder, size and a **×** to remove each one (click a name to go to it), with **Clear** at the bottom. The list is cumulative and survives moving between folders, so you can gather items from several places. **Ctrl-click** (Cmd on a Mac) adds or removes one item; **Shift+↑/↓/PgUp/PgDn/Home/End** add the items you pass over; **Ctrl+Space** toggles the front item (in the native build from 1.1.0-beta.3, plain **Space** does it); **Ctrl+A** adds everything shown; **hold Ctrl and scroll** and every item the helix passes over joins the list; **Esc** or **Clear** empties the list. Items in the list get a gold frame in the helix and the line under the title says how many.
- **Copy** (button or **Ctrl+C**) copies the whole Select list, or the item at the front of the helix when the list is empty. The copied list stays while you move around, so you can go to another folder and **Paste** (button or **Ctrl+V**). Pasted and newly made items are not added to the Select list.
- **New folder** (button, **F10**, or **Ctrl+Shift+N**) asks for a name and creates it in the current folder. In the browser window, Chromium reserves Ctrl+Shift+N, so use the button or F10 there.
- **Names, dates and the New folder / New file / Rename dialogs.** New folder, New file, Rename and Playlist all open the same small dialog: the name, an optional **Add today's date to the name** checkbox, a line showing exactly what the result will be called (for example `MyMix_2026-12-31.m3u`), and **OK** and **Cancel**. The date is always `yyyy-MM-dd` and is added with an underscore before the extension (`notes_2026-12-31.md`; a folder gets `Trips_2026-12-31`). The dialog also shows the folder the item will land in, which matters when you are looking at a flattened view. **New folder** and **New file** are icon-only in the bar (hover for *Create new folder* / *Create new file*). **New file** offers a list of file types with their meaning (`.txt` Plain text, `.md` Markdown, `.csv`, `.json`, `.html`, `.xml`, `.yaml`, `.ini`, `.log`, `.m3u`) or *Other…* to type your own extension, with or without the dot; the file is created empty. **Rename** (icon in the bar, or **F2**) works on the one selected item, or the item at the front, and only the part before the extension is selected so you can just type. Nothing is ever replaced: if the name is taken the dialog says so and stays open. Rename works inside the folder only (it cannot move an item elsewhere), is off for items inside an archive and while flattened, and is off when several items are selected.
- **Cut** (button or **Ctrl+X**) works like Copy, but **Paste** then *moves* the items (the status line says "N cut"; nothing moves until you paste). A move is a rename where it can be, and across drives a copy followed by removal of the original, which happens only when everything under it was copied; otherwise the original is kept and the message says so. Moved items leave the Select list. Files inside archives cannot be moved (use Copy), and a folder cannot be moved into itself.
- **to Zip** puts the Select list (or the item at the front) into a **new zip in the current folder**, named after the item (or after the folder when there are several). Folders are stored with everything in them; links, devices and files inside archives are skipped and reported. The zip is written under a temporary name and only renamed into place when finished. **Hold Shift**, or switch on **Move** (the button beside it, for anyone who cannot hold a key), and the button turns **yellow** and becomes **Move to Zip** (Shift-click it): the finished zip is read back and every checksum verified first, and only then are the originals removed. An original that was not zipped completely, or that contains the zip, is kept. Esc cancels and removes the partial zip.
- **Delete (Shift + Cut, or the Delete key).** Hold **Shift** and **Cut** turns red and reads **Delete**; click it, or press the **Delete** key, to delete the Select list (or the item at the front). It always asks first: *Are you sure you want to delete this / these?*, with the names, how many folders and files are really going (a folder goes with everything in it) and their size. **Cancel is the default**: Enter cancels, and you must press the Delete button. There is **no Trash or Recycle Bin: a deleted item cannot be got back.** A link is removed without touching what it points to; items inside an archive, a drive's top folder and your home folder are refused.
- **Rename with Shift + Copy.** Hold **Shift** and **Copy** turns blue and reads **Rename** (the same as the pencil button and **F2**).
- **Nothing is ever overwritten.** Originals are removed only by Cut + Paste, Move to Zip and Delete, as described here. If a name is taken the copy is called `name (copy)`, `name (copy 2)` and so on (files keep their extension). A folder cannot be pasted into itself or its own subfolders. Symbolic links are copied as links, never followed. Devices, sockets and pipes are skipped. File times and permissions are kept. Anything that could not be copied is reported ("3 skipped: ...").
- **Archives:** files inside a zip or tar archive can be copied out (they are extracted into the folder you paste into), but nothing can be added to an archive, and folders inside an archive cannot be copied yet.
- **Esc** during a long paste cancels it; files already copied are kept, and a file that was half written is removed.
- The copied list lives inside this program (it is not the system clipboard), so it cannot be pasted into another application.
- Security (browser build): the two new endpoints, `/api/mkdir` and `/api/paste`, need the same per-run token and Host check as everything else and accept only JSON `POST`s, so another web page cannot make this program create or copy anything.

## Filter wildcards, copying out of archives, playlists

- **Filter wildcards.** The filter understands the wildcards you know from file managers. `*` is any run of characters, `?` is one character, `[abc]` / `[a-z]` is one of a set and `[!a]` is anything but. A term **with** a wildcard must match the **whole name**: `*.mp3`, `IMG_20??.jpg`, `report-[a-c]*`. A term **without** one still matches anywhere in the name, as before. Separate several terms with `;` and a name matching any of them is kept: `*.jpg;*.png`. Case never matters, and an unfinished `[` is treated as plain text. Hover the filter box for a reminder.
- **Copy out of archives.** Browse a zip (or tar, tgz ...), Select files **and folders** inside it (Shift-click, Ctrl+A, Ctrl+wheel), Copy, go to the destination folder and Paste. Only what you selected is extracted, folders come out whole with their structure, and nothing is overwritten (`name (copy)`). Members that cannot be extracted (encrypted, over the 512 MB limit) are skipped and reported, and the rest is still copied. Cut cannot take things out of an archive (it never changes one); use Copy.
- **Playlist (M3U).** Select some music files (any mix; non-music is left out and reported) and click **Playlist** in the slide-out bar, name it in the dialog (it opens with the folder's name and says where it will be saved), and an `.m3u` is made in the current folder, named as you chose (a taken name gets "(copy)"; nothing is overwritten), and **selected on its own** (the music is unselected, so a Copy does not drag it along by accident). To copy the playlist together with its music, to an MP3 player or phone say, select the playlist and press **Select tracks** in File Details: its files join the Select list. It lists the tracks in the order of your Select list, with `#EXTINF` titles, UTF-8 and CRLF line ends. A track in the playlist's own folder is written as its **bare file name** (what players expect when the playlist and the music sit together). A track in **another folder** is written as a **relative path** from the playlist (`../Albums/One/song.mp3`, `Sub/song.mp3`), so the playlist plays where it is made, and the result message tells you so. Only a track on another drive (Windows) is written as a full path. **If you copy such a playlist together with its music into one folder (to a player, say), the relative paths no longer lead anywhere: select the copy, open File Details, run Check playlist, then Fix.** Fix finds the files next to the playlist again and writes a corrected copy, `<name> (fixed).m3u`, leaving the original alone. **Reading a playlist:** select any `.m3u` / `.m3u8` and File Details lists its tracks under **Playlist**: number, title (from `#EXTINF`, or the file name) and the file as written, with the count and any **missing** files (not found next to the playlist) in red. UTF-8 and older Latin-1 playlists both read correctly; web addresses are listed but not checked. Formats: mp3, m4a, m4b, aac, ogg, oga, opus, flac, wav, wma, aif, aiff, mp2, mpc, ape, wv. Files inside an archive can be listed too (copying extracts them under the same names). If two tracks share a name, the message warns you that a copy into one folder would rename one. **Playing a playlist:** select an `.m3u` / `.m3u8` and the player appears at the bottom of File Details, just as for an MP3. Play, Pause and Stop work the same, **Next track** is added, and **Back** goes to the track before when you are near the start of one. Tracks play one after the other, then the playlist returns to its first track. Entries that are missing, web addresses, or in a format your browser cannot play are skipped, and the note under the player says how many. **Check playlist** (in File Details) looks for missing files, files that have moved, non-UTF-8 text, a missing `#EXTM3U` line, mixed line ends, backslash paths, full paths, repeats and stray titles, and lists what it found. **Fix** saves a corrected copy beside the original as `Name (fixed).m3u` (never over it): it converts to UTF-8, adds the header, makes line ends and slashes consistent, finds moved files again (looking in the playlist's folder and a few levels below), and, only if you tick the boxes, removes missing files and repeated tracks. A playlist inside an archive can be checked but not repaired: copy it out first.

## Flatten

A folder that is itself a link (a Music folder that points at another disk, say) is flattened through the link. Links *inside* the folder are still not followed, so loops cannot happen.

The bar's fourth button, **Flatten** (an icon of rows pouring into one row; hover it for a reminder), turns the current folder into one helix of **every file in it and in all its subfolders**. The line under the title says *Flattened · N files from all subfolders*, each item shows the subfolder it came from, and the details panel's *Location* shows the file's real folder.

- It is **temporary**: going up, home, picking a crumb or any other navigation drops the flattened view. Nothing is remembered.
- **There is no moving down while flattened.** Folders are not listed, and archives are not opened; click **Unflatten** (the same button) to get the folder back.
- New folder and Paste are off while flattened. Copy, Select, previews and checksums work as usual, so it is a quick way to gather files from many folders into the Select list.
- Symbolic links to folders are not followed (no loops); hidden files and folders follow the *Hidden* setting; the list stops at the usual entry limit and says so. A newer navigation cancels a long walk.
- Folders inside an archive cannot be flattened.

## Welcome card and About

At the **first start of each day** a small card appears in the middle of the window: the name, version, a one-line description and who made it. It **closes by itself after 7 seconds** (a thin line along its bottom edge shows the time left), or sooner with its **×**, **Esc**, or a click anywhere else. While the pointer is over it, or keyboard focus is in it (browser version), the clock waits so you can finish reading.

The same card is the **About**. Click the small **?** at the bottom-left corner, or press **?**, to open it any time. It has no timer and stays until you close it (**×**, **Esc**, **?** again, or a click outside it).

It is shown once a day however many times you start the program, and a page reload does not bring it back. To switch it off, start with `-no-splash`.

## When the list is not everything (limits and big moves)

A listing is cut at **20,000 entries** by default (change it in **Settings**, or with the `-max` option, which wins), and a Flatten stops at the same number. When that happens, or when some items could not be read (permissions), a yellow notice appears in a fixed place under the actions bar, for example: *Showing the first 20,000 files. Flatten stopped here because the list is too long to show. Use the filter to narrow it, or unflatten and open a smaller folder.* It is not a pop-up that disappears, and the browser version also announces it to screen readers.

A Flatten that takes longer than half a second shows **Scanning subfolders… N files so far** with a **Cancel** button (**Esc** also cancels in the native version). Cancel leaves the folder exactly as it was. A quick Flatten never shows it.

Moves remove originals, so big ones ask first. **Paste after Cut** and **Move to Zip** with **1,000 or more** items ask you to confirm and say how many items are involved (browser version: press the button again within six seconds; native version: a confirmation box). Copying and to Zip never ask.

## Accessibility

Target: WCAG 2.2 level AA for the browser build. What that means in practice:

- **Screen readers.** The helix is a picture, so the same folder is also offered as a list (`role="listbox"`): each option reads like *"holiday.jpg, Images, 2.4 MB, modified 3 days ago"*, with its position ("5 of 142") and whether it is selected. Only the items near the front exist at any moment, so a 20,000-item folder stays fast. A **Skip to the file list** link is the first thing Tab reaches. Opening a folder, Select all, clearing the list, filtering and Move mode are spoken. Keys work the same whether focus is in the list or elsewhere.
- **Keyboard only.** Everything that needed a modifier key or a right-click has a plain alternative: **Space** or **Insert** selects, **Ctrl+↑/↓** moves without selecting, **Shift+F10** or the **Menu** key opens the actions menu (Show in folder is in it), **Move mode** replaces holding Shift for Move to Zip, and each checksum has a **Copy** button. **Enter** and **Space** now activate a focused button (before, the helix took them). Focus is always visible, including a ring around the helix when the list has focus.
- **Low vision.** Layout reflows down to a 320 px window (400% zoom); the header scrolls sideways when it cannot fit; every button and link is at least 24 × 24 px. Contrast follows your system's *more contrast* and *forced colours* settings.
- **Motion.** If your system asks for reduced motion, the helix jumps instead of gliding and the folder-entry spin is skipped.
- **Not yet.** The colour modes (Type, Size, Age) still rely on colour in the picture itself; the list and the details panel give the same information as text. The **Settings** dialog (gear at the bottom left, or **,**) adds an in-app switch for reduced motion and high contrast; for size, use the browser's zoom. Tooltips (hover text) are extras, not the only way to learn a control's purpose.
- **Checked with:** the axe-core rules for WCAG 2.0–2.2 A/AA (no violations on the main screen), keyboard walk-throughs in a headless browser, and a check that no focused control is covered. Real assistive-technology testing (NVDA, JAWS, VoiceOver, Orca) has **not** been done; if you use one and something is wrong, please say so.

## Settings

Click the **gear** next to the **?** at the bottom left, or press **,** (or **Ctrl+,**). A small dialog opens over the app; changes apply straight away and are remembered (in the same `state.json`). **Reset to defaults** undoes them all.

- **Reduce motion**: the helix jumps instead of gliding and the folder-entry spin is skipped. If your system already asks for reduced motion this is on and cannot be turned off here.
- **High contrast**: brighter text and stronger outlines. Your system's *more contrast* and *forced colours* settings are followed as before; this adds to them.
- **Largest folder listing**: 5,000, 20,000 (default), 50,000 or 100,000 items. A bigger list is slower and uses more memory; the yellow notice still tells you when a list was cut short. If you start the program with `-max`, that number wins for the run and the dialog shows it as fixed.
- **Size**: the browser build has no size setting of its own, because your browser's zoom (**Ctrl and +**, **Ctrl and −**) already does the job and works with the helix. The native build has one (100% to 200%).

- **Match my desktop theme** (added in 1.1.0-alpha.1; off by default): the soft background behind the helix takes its colour from your desktop's accent colour and follows it when it changes. Buttons, the helix and everything functional stay blue, and the background is never lighter than today's, so text stays as readable. It is ignored with High contrast or when your system forces its own colours, and a grey or white accent keeps the blue. It needs a browser that shares the system accent colour (Firefox and Safari do; some Chrome and Edge builds do not, and then the checkbox is disabled). The native build does not have it yet.
## Remembered between runs

The program remembers where you left off, in `state.json` in your user config folder
(`~/.config/helical` on Linux, `~/Library/Application Support/helical` on macOS, `%AppData%\helical` on Windows; mode 0600):

- **Window**: position, size and maximized state of the standalone app window. They are reported by the page while it runs
  and passed back to the browser as `--window-position`, `--window-size` and `--start-maximized` on the next launch.
  Un-maximizing restores the bounds from before maximizing. Invalid or corrupt values are ignored.
- **Folder**: the last folder you were in and the item that was focused. An explicit `-path` always wins.
- **Settings**: what the Settings dialog changed (see above).

Caveats: on Linux/Wayland the compositor may ignore a requested window position (the size is still restored), and on
mixed-DPI multi-monitor setups the position may be slightly off. Delete `state.json` to forget everything.

## Colour modes

The interface uses a blue palette (navy header, bright blue accent). The palette lives in `:root` in `style.css` and the
`NEUTRAL`/band/category tables at the top of `app.js`, so it is easy to change.

- **Type**: folder, doc, pdf, sheet, slide, email, image, media, archive, code, other (fixed extension table in `app.js`).
- **Size**: five fixed bands (<100 KB, 100 KB–1 MB, 1–10 MB, 10–100 MB, 100 MB+); icons also scale with size.
- **Age** (time since modified): ≤30 days, 1–12 months, 1–3 years, 3–7 years, 7+ years.

Bands are fixed, so a colour means the same thing in every folder. In Size and Age modes folders use their recursive
stats (total bytes; newest file in the subtree). A folder with no stats yet, or no files, is neutral grey-blue.

## Folder stats and hard-link semantics

After each listing, the UI calls `/api/stats`, which streams NDJSON: partial snapshots every 400 ms
(`partial: true`, apparent bytes), a final record per subfolder, the folder's own record, then `{"done":true}`.
Four workers walk subfolders in parallel into an in-memory index (10-minute TTL; capped at 4 million file records,
then purged, then reset). The requested folder itself is always re-scanned.

- `bytes` is **unique bytes**, like `du`: a file reachable through several hard links counts once per subtree.
- `apparent` counts every link. The UI shows "130 GB with subfolders (140 GB counting each hard link)".
- Because each subtree is de-duplicated on its own, **siblings can add up to more than their parent** when links span folders.
- Symlinks and junctions are not followed or counted (they show as "Folder (link, not counted)").
- Unreadable folders keep their partial result and are counted in "Unreadable".

## Platform notes

- **Windows**: folders are scanned with `GetFileInformationByHandleEx(FileIdBothDirectoryInfo)` (volume serial + file ID for hard links).
  Only symlink and mount-point reparse points are skipped; OneDrive placeholders and dedup files count normally.
  It falls back to the generic scanner when a file system doesn't support the call. Open/reveal use `ShellExecuteW` directly (no shell).
  Hidden = dot-prefix or HIDDEN/SYSTEM attribute. An empty path lists drive letters without touching the drives.
- **macOS**: `open` / `open -R`. **Linux**: `xdg-open`; reveal opens the parent folder. Hard links are keyed by (device, inode) when `Nlink > 1`.
  The generic scanner on Windows has no file IDs, so it cannot de-duplicate; it is only a fallback.
- The standalone window needs a Chromium-based browser because a native web view needs cgo or third-party libraries,
  which this project avoids. Colour mode is remembered per `-port`, since browser storage is tied to the origin; pass a
  fixed `-port` if you want it to persist between runs.
- `logo.svg` is a placeholder mark; replace it with your own logo.

## Security notes

- Binds to `127.0.0.1` only. Requests whose `Host` isn't `127.0.0.1:port` or `localhost:port` get 403 (DNS rebinding).
- A random 24-byte token is generated at start-up, injected into the page, and required in `X-HELICAL-Token` on every `/api/*` call (constant-time compare). CORS is never approved.
- Headers on every response: CSP (`default-src 'self'; …; frame-ancestors 'none'`), `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`; `Cache-Control: no-store` on the API and index.
- No inline scripts or styles; file names reach the DOM only through `textContent`; no `innerHTML`.
- `/api/open` needs an absolute path, `Content-Type: application/json` and a body under 64 KB. Risky extensions
  (`exe com bat cmd ps1 … sh app command desktop`) return 409 unless `-allow-exec`; the UI then offers "Show in folder".
- Servers: passwords live in memory only. Fingerprints are checked on every connection; a changed one is refused. A server path is never given to the shell; files from a server that can run code are not opened.
- Any local process can read the token by fetching `/`. This is a single-user local tool, not a multi-user service.
- `/api/quit` (POST, token required) stops the program. `ReadHeaderTimeout` is 5 s. The tool reads anything the current user can read. It writes and deletes only when you ask (new items, paste, zip, rename, Delete), and Delete always asks first.

## Tests

`go test ./...` (`stats_test.go`): Unicode names, exact size and mtime; totals and index (TTL, cap); empty folder (newest 0);
hard links in one folder and across folders (skipped if `os.Link` fails); cancelled context aborts `load`;
the full NDJSON stream over `httptest`; the app-window command line (via a stand-in browser on Linux) and the no-browser fallback; `/api/quit`; and the security checks (403 without token / with a foreign Host, 409 for `.exe`).
`preview_test.go` covers the Markdown, DOCX, ODT and RTF readers, the zip-bomb and not-a-zip guards, and the query-token rule (accepted for `/api/file` only).

## Next ideas

See [`ROADMAP.md`](ROADMAP.md). In short: 1.1 adds servers (SFTP first, then FTPS), Send by E-mail and duplicate detection; signed Windows and macOS releases remain an aim.
