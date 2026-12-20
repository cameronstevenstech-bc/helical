# Helical Browser Desktop: native version

The same helix file browser as the parent folder, but **drawn in its own window with no web browser involved**.
From 1.1 this is **the** Helical: new features go into this build only. The browser-window build in the parent folder stays as it was in 1.0 (security fixes only); it remains the build for screen-reader users.

## What is different from the browser-window build

| | browser-window build | native build (this folder) |
|---|---|---|
| Window | a Chrome/Edge/Chromium "app window" | its own window, drawn with [Ebitengine](https://ebitengine.org) |
| Needs an installed browser | yes (Chromium family, or a tab in the default browser) | **no** |
| Local web server, token, CSP | yes | **none** (nothing listens on the network) |
| Dependencies | Go standard library only (1.0) | Ebitengine v2.8.8 and its dependencies; for servers, `golang.org/x/crypto` and `github.com/pkg/sftp` |
| cgo | never | **Windows: no. Linux and macOS: yes** (build on that OS) |
| Folder scanner, hard-link stats, index, open/reveal, remembered state | shared logic (copied into this module) | same logic |

Everything else behaves the same: helix navigation, Type / Size / Age colours, streaming folder stats with
hard-link de-duplication, the detail panel with breakdowns, type-ahead, filter, blocked file types (an in-app
dialog offers "Show in folder"), and remembering the window position/size/maximized state and the last folder
(`native-state.json` in your user config folder, separate from the browser build's file).

## Build

Requires Go 1.22+. The first build needs network access to fetch modules; `go mod tidy` writes `go.sum`.

```sh
./build.sh -v 1.0.0-rc.1        # -s skips tests
```

- **Windows (amd64, arm64)**: cross-compiles from any OS with `CGO_ENABLED=0` (GUI subsystem, no console window;
  `-version` therefore prints nothing on Windows).
- **Linux**: build on Linux. Needs the X11/OpenGL *development* packages to compile
  (Debian/Ubuntu: `libgl1-mesa-dev xorg-dev`). The binary is a single file and only needs the normal system
  libraries at run time (X11 or XWayland, and an OpenGL driver, which every desktop has).
- **macOS**: build on a Mac (Xcode command line tools). `build.sh` also produces `.app` bundle zips for arm64 and amd64.
  The app is unsigned: the first time, open System Settings → Privacy & Security and click Open Anyway (macOS 14 or older: right-click → Open).
- `ci/native-build.yml` is a GitHub Actions template that builds every platform on its own runner.

Tests: `go test ./...`. Because Ebitengine initialises the windowing system at start-up, run them on a headless
Linux machine under a virtual display: `xvfb-run -a go test ./...`.

Flags: `-path`, `-max`, `-allow-exec`, `-mode type|size|age`, `-version`. `-shot file.png` saves a screenshot and exits (for testing).

The wheel is speed-sensitive, the same as in the browser build: scroll slowly and each notch moves one item gently; scroll fast and it speeds up (up to about one and a half times as far per notch). A trackpad glide stays proportional.

## Status: what was and was not verified

Verified on Linux under a virtual display (Xvfb + software OpenGL, with the openbox window manager): rendering in
all three colour modes, keyboard and mouse input, type-ahead, the filter box, the blocked-file dialog, moving and
resizing the window, closing it, and a second launch restoring the same position, size and folder. Unit tests pass
under the race detector. The Windows builds (amd64, arm64) compile and pass `go vet`.

**Not verified**: running on Windows or macOS (the macOS build cannot be made here at all), real GPU rendering,
high-DPI displays, Wayland-only systems without XWayland, and opening files via the OS (the stand-in environment has
no desktop handlers). Please try it on each OS before relying on it.

## Installers

The Windows setup program, the Linux `.deb` / `install.sh` and the macOS installer are described in `packaging/INSTALLING.md` (built by `build-installers.sh`). On Linux the `.deb` installs the launcher system-wide, so the program does not add its own per-user one.

## Audio player (in the details panel)

Select an MP3, WAV or OGG (Vorbis) file and a small player is pinned to the bottom of the details panel: back to start, play/pause, stop, the elapsed/total time and a seek bar you can click. `Shift+Space` plays or pauses: the song in front, or the one already playing or paused (from 1.1.0-beta.3; before, plain `Space`). `Space` selects or unselects the front item. A song keeps playing when you move to other files (see *play-persist* below). It is built on Ebitengine's own audio package (pure-Go decoders), so no extra programs are needed.

- FLAC, M4A, AAC, Opus and WMA are not supported here; the panel says so and **Open** still launches your default player.
- The first Play loads the file; if the machine has no audio output the panel says "No audio output is available."
- Linux needs the ALSA development package to compile (`libasound2-dev`). `build.sh` runs `go mod tidy` each time (it carries on if you are offline).

## Browsing archives

Archive files open like folders: click one, press Enter, or use its **Browse** button, and the helix shows what is inside. The breadcrumb reads `…/photos.zip › 2024`, and Up / Backspace step back out. Supported: **zip, tar, tar.gz / tgz, tar.bz2 / tbz2, and single-file gz / bz2**. All of it uses Go's standard library, so no new dependencies were added and the project stays fully open source. DOCX, XLSX, ODT and the like are zip files too, but are left as documents.

- Inside an archive everything works as usual: previews (documents, PDF, images, audio), Page | Text, Copy text, the statistics and the colour modes.
- Nothing is unpacked up front. Only the file list is read. When you preview or **Open** a file, just that file is extracted to a private temporary folder (hash-named; file names from the archive are never used as paths) and deleted when the program quits. The temporary cache is capped at 1 GB, a single file at 512 MB, and a listing at 100,000 entries.
- **Show in folder** on a file inside an archive reveals the archive itself. Files that can run code (exe, sh, jar …) are still refused by Open, as everywhere else.
- Password-protected zip members are listed but cannot be previewed or opened ("password protected"). Archives inside archives, 7z, rar and xz are not supported (they would need third-party code).
- Members whose names try to climb out of the archive (`../x`) are not listed. Decompression bombs are limited by the size caps above and a scan limit for compressed tar files (2 GB read, 20 s).
- Very large compressed tar files (`.tar.gz`) have to be read through once to list them, so they can take a few seconds to open.

## Taskbar / dock icon on Linux

Linux desktops (GNOME, Pop!_OS, KDE and others) take the taskbar icon from a `.desktop` launcher file, not from the program, so a program started from a folder shows a blank or generic icon. Run this once, from where the program will live:

```
./helical-native-linux-amd64 -install-desktop
```

It writes the icon (four sizes) and a launcher for your user only, into `~/.local/share` (no root needed): the app then appears in the applications menu with its icon, can be pinned to the dock, and the running window is matched to it. If the dock still shows a blank icon, log out and back in once. If you move the program, run the command again; `-uninstall-desktop` removes everything it added. The launcher uses the window class `ebitengine-application` (what the game library reports for every window), which is how the dock pairs the two.

**0.9.0 (Kubuntu 26.04 and other Wayland-only desktops):** Ebitengine 2.8 talks X11 only, so on these desktops the window runs through XWayland and the panel finds its icon by the window's X11 class. The program now gives its window its own class (`helical-browser-desktop-native`, matching the launcher's `StartupWMClass`) instead of Ebitengine's shared one, installs or refreshes its launcher and icon for your user at start (nothing outside `~/.local/share`; use `-no-launcher` to stop that, `-uninstall-desktop` to remove it) and asks KDE to rebuild its cache (`kbuildsycoca6`). If the icon is still blank the first time, log out and back in once.

**Screen flash:** the window no longer switches between steady and render-on-demand drawing while idle on Linux, which is the most likely cause of the flashing under XWayland and KWin. Idle now uses a little more power; `-save-power` brings the old behaviour back.

## Preview tab (documents, PDFs, images)

When a previewable file is selected a small tab appears on the details panel's left edge. Click it (or press `P`) and a white-page preview slides out from behind the panel; the tab stays exactly where it is, so the mouse never has to move, and flips its arrow. While open it follows your selection, closes by itself on files it can't preview, and `Esc`, `P`, the ✕ or the tab close it. Whether you left it open is remembered in `native-state.json`. The wheel scrolls the preview.

**The LibreOffice / OpenOffice family** (from 1.1.0-beta.3): besides `.odt`, `.ods` and `.odp`, the preview reads their templates, flat XML files (`.fodt`, `.fods`, `.fodp`) and master documents, the OpenOffice.org 1.x / StarOffice files (`.sxw`, `.sxc`, `.sxi` and their templates), Base databases (`.odb`: where the data lives and the names of tables, queries, forms and reports, not their contents) and Math formulas (`.odf`, `.sxm`: the formula as typed). Charts and images (`.odc`, `.odi`) and old drawings (`.sxd`) show their saved picture; a flat drawing (`.fodg`) shows its text.

**Bedrock, with csCairn** (from 1.1.0-beta.3): when csCairn's `cairn` command is installed and set up, files and folders csCairn protects as bedrock (never moved or removed) show csCairn's logo just off their icon, and the details say what protects them. Right-click → **Make bedrock** / **No longer bedrock**, or `Ctrl+B`, switches it (the front item, or everything on the Select list). Helical never writes bedrock itself: it runs `cairn bedrock add` / `cairn bedrock release` and reads `cairn bedrock list`. Something protected through a folder above it or a pattern is changed in csCairn. Without csCairn, none of this appears.

**Drawings** (from 1.1.0-beta.3): LibreOffice Draw files (`.odg`, `.otg`) preview as the small picture of the first page that LibreOffice saves inside them (at most 256 pixels across, so soft when enlarged). A drawing saved without one says so.

**Preview switch** (from 1.1.0-beta.3): a small document tab tucked behind the top-left edge of the details panel shows whether preview is on: a dim outlined page when off, a solid bright page with a soft glow when on. It and clicking it switches preview on or off even when the file in front cannot be previewed. With preview on, the drawer steps aside for files it cannot preview and comes back by itself on the next one it can. `Ctrl+P` (`Cmd+P` on a Mac) does the same from the keyboard. `F11` switches full screen on and off.

- **The tab only appears when a preview will actually show.** It is hidden for unsupported or oversized files (documents 20 MB, images 64 MB, PDFs 200 MB), for PDFs when `pdftoppm`/`pdfinfo` are not installed, and for any file whose preview failed to load (you get a short message instead).
- **Documents** (DOCX, ODT, RTF, Markdown, TXT/LOG) use the same standard-library readers as the browser build. Headings, lists, tables, quotes and code are laid out; bold/italic inside a paragraph is not styled in the native app; images and text boxes are left out; links are not clickable. Very long documents are shortened with a note.
- **PDF** pages are drawn by calling poppler's `pdftoppm` (and `pdfinfo`) as separate programs, one page at a time as you scroll, so nothing is linked into this program. Install poppler: `sudo apt install poppler-utils` (Linux), `brew install poppler` (macOS), or poppler for Windows on your PATH.
- **Images** (PNG, JPEG, GIF, BMP, ICO, and TIFF from 1.1.0-beta.3): shown as a thumbnail that fits the details panel (like the audio player, it is part of the panel) and, when you click it, large in the preview. ICO files show their largest picture (PNG or old-style bitmap, with transparency). TIFF (`.tif`, `.tiff`): uncompressed, LZW, Deflate (Zip), PackBits and fax (CCITT G3/G4) pages, 8 and 16 bits; a file with several pages shows the first. JPEG compression inside a TIFF is not read (the panel says the TIFF cannot be previewed). Pictures larger than 120 megapixels are not decoded, whatever the format, so a huge scan cannot use gigabytes of memory. WebP, SVG and others have no native preview.
- **Page | Text:** documents and PDFs have a switch in the preview's header. Text mode shows plain text and adds a **Copy text** button. PDF text needs `pdftotext` (also in poppler); without it the switch is hidden for PDFs. Copying uses the system's own tool: `wl-copy`, `xclip` or `xsel` on Linux (install one), `pbcopy` on macOS, `clip` on Windows.
- Below 900 px window width the details panel is hidden, but the tab and preview still work from the window's right edge.

## Scripts, code and plain text (from 1.1.0-beta.3)

- **Preview shows them as text, in a monospace font, and never runs anything.** Scripts (`.sh`, `.bash`, `.zsh`, `.fish`, `.py`, `.rb`, `.pl`, `.php`, `.lua`, `.ps1`, `.bat`, `.cmd`, `.js`…), code (`.c`, `.go`, `.rs`, `.java`, `.ts`…) and settings and data files (`.json`, `.yaml`, `.toml`, `.ini`, `.conf`, `.xml`, `.sql`, `.service`, `.desktop`…). Tabs show as four spaces; long lines are cut at the page width.
- **No extension, or one Helical doesn't know:** the file previews as text when its first 8 KB are text (UTF-8 or UTF-16, no NUL bytes), so `README`, `LICENSE`, `Makefile` and dotfiles work. One that starts with `#!` is treated as a script. Files on a server or inside an archive are judged by extension only.
- **Open on a script asks first:** **Show as text** (the default; Enter), **Run it…**, or **Cancel**. **Shift+Enter** (Shift+Open) goes straight to "Run it?". Run always asks once more, says it runs with your permissions, and there Enter alone means Cancel.
- **How a script runs** (Settings → Scripts and text → Run a script): **in a terminal window** (the default: Konsole, GNOME Terminal, xfce4-terminal, kitty, Alacritty, xterm or `$TERMINAL`; it waits for Enter before closing) or **quietly**, with the exit code and the last lines of output shown when it ends. An executable script with a `#!` line runs as itself; otherwise the line's program, or the usual one for the extension (`python3`, `bash`, `ruby`, `pwsh`…). Windows scripts aren't run on Linux, and the other way round. Scripts on a server or inside an archive are never run.
- **Programs** with no telling extension (a Linux binary marked executable) are refused by Open, as `.exe` is.
- **Settings → Also show as text:** more extensions to preview as text (`nim, fish, ahk`). They add to the built-in list; they never take anything off it.
- Windows and macOS running is written but not yet tried on those systems.

## Spreadsheets and slides

`csv tsv xlsx xlsm ods` and `pptx odp` open in the same preview drawer. Spreadsheets are grids with every visible sheet stacked under its name (not tabs); the first 200 rows and 30 columns of each sheet are shown, with a note when there is more. Column widths follow the content. Dates and number formats are applied; formulas are not recalculated, so the last saved values are shown. Slides are an outline: title, text with bullet levels, tables and speaker notes (pictures, charts and shapes are not drawn). Text mode gives tab-separated cells for **Copy text**. They also work inside archives. Legacy `.xls` and `.ppt` are not supported. Standard library only.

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

- **Select list:** a plain click still opens an item. The **Select** button, to the right of *Show in folder* in the details panel, adds the front item to the list (the button then reads *Unselect*). **Shift-click** on an item does the same without opening it. As soon as the list has something in it, it replaces everything from *Files by type* down in the details panel and grows below the item's details: name, folder, size and a **×** to remove each one (click a name to go to it), with **Clear** at the bottom. The list is cumulative and survives moving between folders, so you can gather items from several places. **Ctrl-click** (Cmd on a Mac) adds or removes one item; **Shift+↑/↓/PgUp/PgDn/Home/End** add the items you pass over; **Space** toggles the front item; **Ctrl+A** adds everything shown; **hold Ctrl and scroll** and every item the helix passes over joins the list; **Esc** or **Clear** empties the list. Items in the list get a gold frame in the helix and the line under the title says how many.
- **Copy** (button or **Ctrl+C**) copies the whole Select list, or the item at the front of the helix when the list is empty. The copied list stays while you move around, so you can go to another folder and **Paste** (button or **Ctrl+V**). Pasted and newly made items are not added to the Select list.
- **New folder** (button, **F10**, or **Ctrl+Shift+N**) asks for a name and creates it in the current folder. In the browser window, Chromium reserves Ctrl+Shift+N, so use the button or F10 there.
- **Names, dates and the New folder / New file / Rename dialogs.** New folder, New file, Rename and Playlist all open the same small dialog: the name, an optional **Add today's date to the name** checkbox, a line showing exactly what the result will be called (for example `MyMix_2026-12-31.m3u`), and **OK** and **Cancel**. The date is always `yyyy-MM-dd` and is added with an underscore before the extension (`notes_2026-12-31.md`; a folder gets `Trips_2026-12-31`). The dialog also shows the folder the item will land in, which matters when you are looking at a flattened view. **New folder** and **New file** are icon-only in the bar (hover for *Create new folder* / *Create new file*). **New file** offers a list of file types with their meaning (`.txt` Plain text, `.md` Markdown, `.csv`, `.json`, `.html`, `.xml`, `.yaml`, `.ini`, `.log`, `.m3u`) or *Other…* to type your own extension, with or without the dot; the file is created empty. **Rename** (icon in the bar, or **F2**) works on the one selected item, or the item at the front, and only the part before the extension is selected so you can just type. Nothing is ever replaced: if the name is taken the dialog says so and stays open. Rename works inside the folder only (it cannot move an item elsewhere), is off for items inside an archive and while flattened, and is off when several items are selected.
- **Cut** (button or **Ctrl+X**) works like Copy, but **Paste** then *moves* the items (the status line says "N cut"; nothing moves until you paste). A move is a rename where it can be, and across drives a copy followed by removal of the original, which happens only when everything under it was copied; otherwise the original is kept and the message says so. Moved items leave the Select list. Files inside archives cannot be moved (use Copy), and a folder cannot be moved into itself.
- **to Zip** puts the Select list (or the item at the front) into a **new zip in the current folder**, named after the item (or after the folder when there are several). Folders are stored with everything in them; links, devices and files inside archives are skipped and reported. The zip is written under a temporary name and only renamed into place when finished. **Hold Shift** and the button turns **yellow** and becomes **Move to Zip** (Shift-click it): the finished zip is read back and every checksum verified first, and only then are the originals removed. An original that was not zipped completely, or that contains the zip, is kept. Esc cancels and removes the partial zip.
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
- **Playlist (M3U).** Select some music files (any mix; non-music is left out and reported) and click **Playlist** in the slide-out bar, name it in the dialog (it opens with the folder's name and says where it will be saved), and an `.m3u` is made in the current folder, named as you chose (a taken name gets "(copy)"; nothing is overwritten), and **selected on its own** (the music is unselected, so a Copy does not drag it along by accident). To copy the playlist together with its music, to an MP3 player or phone say, select the playlist and press **Select tracks** in File Details: its files join the Select list. It lists the tracks in the order of your Select list, with `#EXTINF` titles, UTF-8 and CRLF line ends. A track in the playlist's own folder is written as its **bare file name** (what players expect when the playlist and the music sit together). A track in **another folder** is written as a **relative path** from the playlist (`../Albums/One/song.mp3`, `Sub/song.mp3`), so the playlist plays where it is made, and the result message tells you so. Only a track on another drive (Windows) is written as a full path. **If you copy such a playlist together with its music into one folder (to a player, say), the relative paths no longer lead anywhere: select the copy, open File Details, run Check playlist, then Fix.** Fix finds the files next to the playlist again and writes a corrected copy, `<name> (fixed).m3u`, leaving the original alone. **Reading a playlist:** select any `.m3u` / `.m3u8` and File Details lists its tracks under **Playlist**: number, title (from `#EXTINF`, or the file name) and the file as written, with the count and any **missing** files (not found next to the playlist) in red. UTF-8 and older Latin-1 playlists both read correctly; web addresses are listed but not checked. Formats: mp3, m4a, m4b, aac, ogg, oga, opus, flac, wav, wma, aif, aiff, mp2, mpc, ape, wv. Files inside an archive can be listed too (copying extracts them under the same names). If two tracks share a name, the message warns you that a copy into one folder would rename one. **Playing a playlist:** select an `.m3u` / `.m3u8` and the player appears at the bottom of File Details, just as for an MP3. Play, Pause and Stop work the same, **Next track** is added, and **Back** goes to the track before when you are near the start of one. Tracks play one after the other, then the playlist returns to its first track. Entries that are missing, web addresses, or not MP3, WAV or OGG are skipped, and the note under the player says how many. **Check playlist** (in File Details) looks for missing files, files that have moved, non-UTF-8 text, a missing `#EXTM3U` line, mixed line ends, backslash paths, full paths, repeats and stray titles, and lists what it found. **Fix** saves a corrected copy beside the original as `Name (fixed).m3u` (never over it): it converts to UTF-8, adds the header, makes line ends and slashes consistent, finds moved files again (looking in the playlist's folder and a few levels below), and, only if you tick the boxes, removes missing files and repeated tracks. A playlist inside an archive can be checked but not repaired: copy it out first.

## Flatten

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

## Accessibility in the native build

The native window is drawn entirely by the graphics library, and I found no ready way to give it a screen-reader tree. **Screen-reader users should use the browser build**, which offers the folder as a real list and is checked against WCAG 2.2 AA. In the native build:

- Every action has a keyboard route: **Space** selects or unselects, **Shift+Space** plays or pauses music, **Insert** selects and moves on, keypad **+** selects and keypad **-** unselects (one way each), **Ctrl+Home** goes to the home folder, **F2** renames, **F5** refreshes the open folder (lists it again and re-counts every folder below it from the disk), **Ctrl+↑/↓** moves without selecting, **Shift+F10** or the **Menu** key opens the actions menu (Show in folder is in it), **Alt+←** or **Alt+↑** goes up a folder, **F9** shows or hides the File actions slide-out, **F1** shows or hides the help slide-out (a short list of the shortcuts; its tab sits under the File actions tab), **Shift+arrows** select a range.
- **Move** (a button in the slide-out bar, next to to Zip) does what holding Shift does for Send to Zip, for anyone who cannot hold a key.
- Each checksum has a **Copy** button (no Shift-click or right-click needed).
- There is no operating-system reduced-motion signal here; use **Settings** (gear at the bottom left, or **,**) for reduced motion, a brighter-text contrast option and interface size (100–200%).

## Servers (SFTP and FTPS)

The **Servers** button (or **Ctrl+S**) (next to ~) connects to another computer over SFTP, the file part of SSH: a Raspberry Pi, a Linux machine, a NAS or a web host with SSH. Its folders then open on the helix like any other, with the server first in the path bar.

- **The Servers menu** lists the servers you are connected to, the hosts in your `~/.ssh/config` and servers used before (with Disconnect and Forget), then **Connect to an SFTP server…**, where you type `name`, `user@name` or `user@name:port`. You can also start the program on a server folder: `helical-native -path sftp://pi@raspberrypi.local/home/pi`.
- **Password:** your SSH keys and a running ssh-agent are tried first (agent on Linux and macOS). If the server wants a password it is asked for, kept in memory until you quit or Disconnect, and never saved. The typing shows as dots.
- **Fingerprint:** the first time, Helical shows the server's fingerprint (the same one `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` shows on the server) and asks. Only the **Trust and connect** button accepts it; Enter there means Cancel. Trusted servers are remembered in Helical's own `known_hosts`; servers already in `~/.ssh/known_hosts` are recognised without asking. A server whose fingerprint has changed is refused.
- **Works on a server:** browse, preview, Open (a temporary copy is fetched first), Copy and Paste both ways and between servers, Rename (F2), New folder, New file, Delete (asks first). Uploads are written to a hidden temporary name, size-checked, then renamed into place; nothing is overwritten. A dropped connection is reopened once by itself.
- **Not on a server yet** (greyed, or a message says so): Move (Cut + Paste), Send to Zip, Flatten, playlists, folder sizes, Show in folder.
- **Raspberry Pi:** SSH is off by default on Raspberry Pi OS (`sudo raspi-config`, Interface Options, SSH). If `raspberrypi.local` is not found, use the Pi's IP address (`hostname -I` on the Pi).

**History (from 1.1.0-beta.3):** each Connect box has a drop-down of the servers you used before: click the ▾ at the end of the field or press ↓. Typing filters it, a click takes one, ↑ and ↓ walk through it, Escape closes it and Shift+Delete removes the one chosen. Forget asks first (Enter alone means No). Only servers that answered are kept (not mistyped names), the last 50, without passwords; Forget in the Servers menu removes one too.

### FTPS (from 1.1.0-beta.3)

FTPS is FTP with encryption (TLS), offered by many NAS boxes, web hosts and public file servers. Plain, unencrypted FTP is not supported.

- **Connect to an FTPS server…** takes `user@name` or `user@name:port`, then asks for the password (memory only, as for SFTP). **Connect to an FTPS server, anonymously…** takes `name` or `name:port` and logs in as `anonymous` with no password, for public servers that allow it. You can also type `ftps://…` in either box, or start on one: `helical-native -path ftps://anonymous@ftp.example.org/pub`. A server with no user in its name is logged into anonymously, as in `ftp://` web links.
- **Encryption:** port 990 uses implicit TLS; any other port (21 is the usual) uses explicit TLS (`AUTH TLS`), with the file transfers encrypted too. TLS 1.3 is used where the server offers it, otherwise 1.2. Each file transfer resumes the login's encrypted session, as many servers require; a server that only resumes by the older session IDs (not tickets) refuses transfers with a 425 message, because Go's TLS cannot do that.
- **The certificate is always checked**, against the authorities your system trusts and the server's name. If that fails (a NAS or home server with a self-signed certificate, for example), Helical shows why, who the certificate is for, until when it is valid and its SHA-256 fingerprint, and asks, as for a new SSH server. Only the **Trust and connect** button accepts it; Enter there means Cancel. Trusted certificates are remembered in `ftps_certs` in Helical's settings folder (for example `~/.config/helical/ftps_certs`). A server that later shows a different certificate is refused; if you know it got a new one, remove its line from that file.
- **Works the same as SFTP:** browse, preview, Open, Copy and Paste both ways and between servers, Rename, New folder, New file, Delete. Uploads go to a hidden temporary name, are size-checked, then renamed into place. FTP cannot make links, and where the server cannot set file dates (no `MFMT`), copies get the server's date.
- **Hidden files:** servers that only offer the older `LIST` command (vsftpd, for one) may leave out names starting with a dot, so those don't appear or get copied from such a server.

## Settings

Click the **gear** next to the **?** at the bottom left, or press **,** (or **Ctrl+,**). A dialog opens over the app; **Tab** moves between its parts, **Space** or **Enter** changes one, **←/→** pick a size or a limit, **Esc** or **Done** closes it. Changes apply straight away and are remembered in `native-state.json`. **Reset to defaults** undoes them all.

- **Reduce motion**: lists jump instead of gliding and the folder-entry spin is skipped. There is no operating-system signal for this in the native build, so the switch is the only way.
- **High contrast**: brighter text. (The browser build also strengthens outlines and follows the system's contrast setting; the native build does not yet.)
- **Interface size**: 100%, 125%, 150% or 200%, on top of your display's own scaling. At large sizes in a small window the program name in the top bar is dropped so the buttons never overlap.
- **Match my desktop theme** (Appearance): the soft background behind the helix takes the hue of your desktop's accent colour and follows it when it changes (checked every few seconds). Buttons, focus rings and the helix stay blue, and the background is never lighter than the usual blue, so text keeps its contrast. A grey accent gives a neutral grey. Not used with High contrast. The accent colour comes from KDE Plasma (`AccentColor` in `~/.config/kdeglobals`), GNOME 47 or later (`gsettings`), Windows (the accent colour in Personalisation) or macOS (System Settings, Appearance). If none is found, the background stays blue and the dialog says so.
- **Right-click opens the menu where I click** (Mouse; on by default from 1.1.0-beta.2): the right-click menu opens at the pointer and is about the item you clicked, and the helix stays still while you choose. Picking an action then brings that item to the front and does it (so a Rename or Delete dialog shows the right item). Right-click on empty space gives the folder's menu (Paste, New folder, New file). Switch it off for the 1.0 way: the clicked item spins to the front first and the menu is about it. The Menu key and Shift+F10 always open the menu for the front item.
- **Largest folder listing**: 5,000, 20,000 (default), 50,000 or 100,000 items. If you start the program with `-max`, that number wins for the run and the dialog shows it as fixed.

## When the list is not everything (limits and big moves)

A listing is cut at **20,000 entries** by default (change it in **Settings**, or with the `-max` option, which wins), and a Flatten stops at the same number. When that happens, or when some items could not be read (permissions), a yellow notice appears in a fixed place under the actions bar, for example: *Showing the first 20,000 files. Flatten stopped here because the list is too long to show. Use the filter to narrow it, or unflatten and open a smaller folder.* It is not a pop-up that disappears, and the browser version also announces it to screen readers.

A Flatten that takes longer than half a second shows **Scanning subfolders… N files so far** with a **Cancel** button (**Esc** also cancels in the native version). Cancel leaves the folder exactly as it was. A quick Flatten never shows it.

Moves remove originals, so big ones ask first. **Paste after Cut** and **Move to Zip** with **1,000 or more** items ask you to confirm and say how many items are involved (browser version: press the button again within six seconds; native version: a confirmation box). Copying and to Zip never ask.

## Handles, footer and the helix line

When the details panel has more than fits, a small dim handle (▾) at its bottom scrolls it down, and once you have scrolled, a matching ▴ at the top scrolls back up. A bar along the bottom of the window carries the key hints on the left and "Built with Claude by csTechnologies" on the right. The helix fades out before it reaches the banner above or the bar below. The coil is drawn in depth order with the icons, so the nearest icons sit on top of the line; the line is 75% opaque, thicker and has a soft glow.

Known limitations: on Linux the program (including `-version`) needs a display, because Ebitengine initialises the windowing system before `main` runs; the embedded fonts (Go Regular/Bold) have no CJK or emoji glyphs, so such file names show missing-glyph
boxes; there is no IME input in the filter box; the breadcrumb is not draggable. When idle, the window renders only on demand.

> AI-generated code (built with Claude by csTechnologies). An independent personal project, provided as is; review it before relying on it.
