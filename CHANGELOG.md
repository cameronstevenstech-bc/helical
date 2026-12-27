# Changelog

All notable changes, newest first. The same list is kept in `ROADMAP.md` under "Done recently". Versions before 0.10.0 were prototypes and are not listed.

## 1.1.0-beta.3 (development)

- **macOS left out for now** (Cameron, 27 Dec; as in 1.0.0-rc.7): releases are for Windows and Linux. The release workflow no longer builds or packages macOS, and the CI no longer compile-checks it. The macOS code and installer scripts stay, for when it can be tested on a real Mac (about March 2027).

- **Filter presets** (native build; Cameron, 25 Dec): a ▾ button in the filter bar lists presets that fill in the usual file types of a kind: Pictures, Documents, Spreadsheets, Presentations, Audio, Video, Drawings, Archives, Scripts and code, Playlists (each row shows its patterns). A click replaces the filter; Shift-click adds the preset to it (Pictures + Video, say). Your own patterns can still be typed in the same form (`*.jpg;*.gif`). A fixed list, no editor.

- **Several songs selected play one after the other** (native build; Cameron, 25 Dec): playing a song that is on the Select list with other songs plays them all in Select-list order from that song, with **Next** and Back as for a playlist, moving on when one ends. **Shift+→** and **Shift+←** are Next and Back (start of the track, or the one before) for a playlist or a selection; Help lists them.
- **Colour is a palette icon** (native build; Cameron, 25 Dec): the word "Colour:" in the header is now a small palette icon by the Type, Size and Age buttons. Hovering says what it is; a click opens a caption box that explains the three ways of colouring and where the colours are listed. Any click or Esc closes it.

- **Fix: an idle window no longer keeps a processor busy** (native build, Linux; Cameron, 25 Dec: Helical was his busiest program at 68% of a thread, about 7 hours of processor time). On Linux the window stays on steady vsync (changing the frame mode flashed the window on KWin), and it painted the whole helix every frame even when nothing moved. Now, while nothing moves, it repeats the last picture instead: any input or anything busy (loading, counting, music, a toast, an open menu, a text box) paints again at once and for 600 ms after, and one picture a second is painted anyway. In a test, an idle window went from painting every frame to painting once a second. Other systems already dropped to render-on-demand when idle; `-save-power` still does that on Linux.

- **A real answer instead of "permission denied"** (native build, Linux; Cameron, 21 Dec): before Paste, Zip, New folder, New file or Rename writes into a folder, Helical checks that it can, and if not says why and what to do. *Nothing is mounted* at a folder under /mnt, /media or /run/media: it says the folder is an empty one on the main disk, and when a drive of that name is mounted somewhere else, says where with a **Go there** button (and, when /etc/fstab mounts it at the first place, how to use that). *A read-only drive*: says so, with the usual causes (Windows Fast Startup for NTFS, a write-protect switch or file system error for a stick). *A folder or drive that belongs to someone else*: for FAT32, exFAT and NTFS drives, the uid=/gid= mount options to add, since chown cannot change them; for other drives the `sudo chown` command; for system folders, to choose one in your home folder. *Your own read-only folder*: the `chmod u+w` command. Items skipped during a copy now say *too big for this drive (FAT32 holds up to 4 GB)*, *the drive is full*, *the drive is read-only* or *this drive does not accept that name (: ? * " < > | \\)* instead of the system's wording. Other systems keep the per-item reasons.

- **Fix: folder counts follow files moved in or out** (both builds; Cameron, 19 Dec; also on the 1.0 line): the size and file count under a folder came from a scan kept for up to 10 minutes, so after files were moved to or from a folder (in Helical or elsewhere) returning to it could show the old numbers. Each kept scan now remembers the folder's own modified time and is read again when that has changed. **F5** refreshes the open folder: it is listed again and every folder below it is re-counted from the disk, which also catches a file that only changed size. Help lists it.

- **The welcome card and About block the window while they show** (native build; Cameron, 18 Dec): no scrolling, keys or clicks reach the helix behind them. A click away from the card (any mouse button) only dismisses it, so it no longer also selects or opens what was under the pointer. Esc and ? still close it.

- **Fix: the window opens wholly on one screen** (native build; Cameron's report of 11 Dec, found with `-debug` on 18 Dec): a window saved on a big screen (2083 pixels wide on a 4K screen) was reopened across a narrower one (a 1440-wide portrait screen); the window manager squeezed it, but Ebitengine kept drawing for the saved size, leaving a black strip and a cut-off bottom. Now the saved window is fitted inside the screen that holds most of it, never larger (on Linux, X11's RandR gives each screen's real place and size, rotation included; elsewhere it is kept within the size of the screen it opens on); once open, Ebitengine is told the window's real size if the window manager changed it; and the size saved is the size the window really had.

- **Scripts, code and plain text preview as text** (native build; Cameron, 16 Dec): scripts (`.sh`, `.py`, `.ps1`, `.bat`, `.rb`, `.pl`, `.php`, `.lua`, `.js`…), code and settings or data files (`.json`, `.yaml`, `.toml`, `.ini`, `.conf`, `.xml`, `.sql`…) show in the preview in Go Mono; previewing never runs anything. Files with no extension, or one Helical does not know, preview as text when their start is text; one starting with `#!` counts as a script. All plain text (`.txt`, `.log`, Markdown code blocks) is now monospace too.
- **Open on a script asks first** (native build): **Show as text** (default), **Run it…** or **Cancel**; **Shift+Enter** asks only "Run it?", where Enter alone means Cancel. A script runs **in a terminal window** or **quietly** with its output shown afterwards, chosen in **Settings → Scripts and text** (terminal by default). Scripts on a server or in an archive are never run; programs with no telling extension are refused like `.exe`. Running on Windows and macOS is written but not yet tried there.
- **Settings → Also show as text** (native build): extra extensions to preview as text. **Settings has two columns** on wide windows, to make room.

- **Safety: Open no longer hands more script types to the system** (both builds; Cameron, 16 Dec): `.py`, `.pyw`, `.rb`, `.pl`, `.php`, `.lua`, `.tcl`, `.bash`, `.zsh`, `.fish` and other script, program and installer types (`.appimage`, `.run`, `.bin`, `.jnlp`…) joined the list Open refuses to pass on, as `.sh`, `.ps1`, `.bat` and `.exe` already were. On Windows with Python installed, opening a `.py` ran it.

- **Forget asks first** (native build; Cameron, 15 Dec): "Forget this server?" with **Yes** and **No**; Enter alone means No.

- **History in the Connect boxes** (native build; Cameron, 15 Dec): each Connect box (SFTP, FTPS, FTPS anonymously) has a drop-down of the servers used before: the ▾ at the end of the field or ↓ opens it, typing filters it, a click takes one, ↑/↓ walk through the matches (↑ past the first brings back what you typed), Escape closes it, and Shift+Delete removes the one chosen. A name is kept only once the server answered (connected, or refused it: wrong password, a certificate or host key to accept, an FTP refusal), so mistyped names that reached nothing are not offered again. The last 50, newest first, in `connect_history` in Helical's settings folder; no passwords. Forget in the Servers menu removes a server from it too.

- **Fix: Forget a server now always works** (native build; Cameron, 15 Dec): a server whose connection had died (dropped, or refused after logging in) stayed in the Servers menu after Forget, because the dead connection was still held. Forget now drops the connection too.

- **Paste in the name, server and password boxes** (native build; Cameron, 15 Dec): Ctrl+V (Cmd+V on a Mac) or Shift+Insert pastes the first line of the clipboard; around a server name, spaces are trimmed. On Linux it reads the clipboard over X11 itself, so no clipboard program needs installing (Helical's window is an X11 one, through XWayland on Wayland desktops, which share their clipboard with it); `wl-paste`, `xclip` or `xsel` are used only if that fails. macOS uses `pbpaste`, Windows PowerShell's `Get-Clipboard`.
- **`-debug` logs the FTPS conversation**: with `-debug FILE`, connecting to an FTPS server writes the commands and the server's answers to the log, with the password left out (at most 3,000 lines), so a server that refuses Helical can be diagnosed from the log.

- **TIFF preview** (native build; Cameron, 14 Dec): `.tif` and `.tiff` show as a thumbnail in the details panel and large in the preview drawer, like other pictures. Uncompressed, LZW, Deflate, PackBits and fax (CCITT G3/G4) TIFFs, 8 and 16 bits; the first page of a multi-page file. JPEG compression inside a TIFF is not read, and the panel says the TIFF cannot be previewed. Uses `golang.org/x/image/tiff`, from a library already in use (no new dependency). Any picture over 120 megapixels is no longer decoded, so a huge scan cannot use gigabytes of memory. Known quirk: a fax-compressed TIFF marked "min-is-black" (unusual; ImageMagick can write one) shows in reverse; ordinary scans and faxes ("min-is-white") are right.

- **FTPS** (native build): Servers now connects to FTP servers with encryption, with an account (**Connect to an FTPS server…**: `user@name`, password asked for and kept in memory only) or **anonymously** (`name`, no password; for public servers). Paths look like `ftps://user@name/folder`. Explicit TLS on any port, implicit TLS on 990; plain FTP is not supported. The server's certificate is checked against the system's trusted authorities and the server's name. One that fails (for example a NAS with a self-signed certificate) is **trusted on first use, as for SSH** (Cameron, 14 Dec): Helical shows why it failed, who it is for, until when, and its SHA-256 fingerprint, and connects only if you press **Trust and connect** (Enter alone means Cancel). It is then remembered in `ftps_certs` in Helical's settings folder (one `host:port fingerprint` line per server), checked again on every connection (the file transfers too), and a server that later shows a different certificate is refused, with the file to edit if you know it changed. Everything that works on an SFTP server works on an FTPS one: browse, preview, Open, Copy and Paste both ways and between servers, Rename, New folder, New file, Delete with confirmation, the same hidden temporary name and size check for uploads, and a dropped connection reopened once. Uses `github.com/jlaffaye/ftp` v0.2.4 (ISC). TLS 1.3 where the server offers it, otherwise 1.2. Helical opens the file-transfer connections itself, so each resumes the login's encrypted session (servers such as Rebex and FileZilla Server refuse transfers otherwise, with "425"; Go can resume from session tickets, not from older session IDs, so a server that offers only those still refuses) and is closed gently, reading what the server still sends (with TLS 1.3, uploads to vsftpd otherwise lost their end: unread session tickets made the system reset the connection). Tested against vsftpd 3.0.5 here (anonymous and password, explicit and implicit TLS, untrusted and wrong-name certificates); not yet against other servers.
- **SFTP and FTPS share one code path** (native build): every server operation goes through one interface (`rfs` in `remote.go`), so the native build's `remote.go` is no longer the same file as the browser build's, which stays at 1.0. SFTP was re-tested against OpenSSH after the change.

- **Helical takes the keyboard when used** (native build, Linux): turning the wheel over Helical, or clicking it, while another window has the keyboard asks the window manager to make Helical the active window, so the next keys reach it. It uses the standard freedesktop request a taskbar uses (`_NET_ACTIVE_WINDOW`, over X11, which is how Ebitengine's window runs on Linux, also on Wayland desktops through XWayland). The window manager has the last word: if it says no, nothing changes. Tested with Openbox; not yet with KDE's KWin. Windows and macOS already give the keyboard to a clicked window.

- **The wheel turns the helix over a picture** (native build): the preview drawer and the details panel take the wheel only when they have something to scroll (a long document, a tall panel). Over a picture or a short page, the wheel turns the helix as it does everywhere else.

- **Test builds keep their own settings** (native build): a build whose version has `-dev.` in it saves the window place, the folder last open and preview on or off in `native-state-dev.json`, so trying a test build no longer changes how the installed Helical opens. Saved servers and accepted host keys are still shared.
- **`-debug FILE`** (native build): writes a log of the screens (names, sizes, scales), the window (place, size, monitor), and every click, wheel turn and pointer move as Helical sees them, with the part of the window each lands in. For reports of mouse or screen trouble that only show on one machine. Letters and digits typed are counted, not written down.

- **The helix makes room for the preview** (native build): as the preview drawer slides in, the helix narrows and moves left so nothing hides behind the drawer, and it widens again as the drawer closes. On smaller windows the drawer is a little narrower (never under 480) so the helix keeps room for its labels.
- **The preview drawer starts below the File actions slide-out** (F9), so the two never overlap.
- **Space selects, Shift+Space plays** (native build): Space selects or unselects the front item, whatever it is, so you can review files and pick them as you go. **Shift+Space** plays or pauses music: the song in front, or the one already playing or paused while you look at other files. (Before, Space only played and paused music.) Ctrl+Space is no longer needed and is gone. The help lists: Select or unselect, Space or Shift-click; Play or pause music, Shift+Space.
- **Preview switch** (native build): a small document tab tucked behind the top-left edge of the details panel shows whether preview is on and switches it on or off (off: a dim outlined page; on: a solid, bright page with a soft glow, so the state shows in the shape as well as the light), even when the file in front cannot be previewed. With preview on, the drawer opens by itself when a file that can be previewed comes to the front. **Ctrl+P** (Cmd+P on a Mac) does the same from the keyboard; **P** still opens and closes the preview on a file that can be previewed, and otherwise jumps to names starting with P.
- **F11: full screen and back** (native build).
- **Bedrock, with csCairn** (native build; only when csCairn's `cairn` command is installed and set up): items csCairn protects show csCairn's logo floating just off their icon (fainter when protected through a folder above or a pattern), and the details say so. **Right-click → Make bedrock / No longer bedrock**, or **Ctrl+B**, switches it, for the front item or the Select list. Helical asks csCairn to make every change (`cairn bedrock add` / `release`) and reads `cairn bedrock list`, using csCairn's own matching rules; something protected through a folder or a pattern is changed in csCairn. Helical finds `cairn` on the PATH or where csCairn installs it (`~/.local/bin`), so it also works when started from the desktop menu before that folder is on the PATH; if csCairn answers with an error, Helical says so once. Links are followed the way csCairn follows them, so a link in the home folder to a folder on a csCairn drive (for example `~/Documents` → `/storage/Documents`) shows and changes that folder's bedrock.
- **Ctrl+S opens the Servers menu.** The letter of each Ctrl shortcut is underlined where it appears in a label: **S**ervers, **C**opy, Select **a**ll, **P**review, **B**edrock.
- **The whole LibreOffice / OpenOffice family previews** (native build):
  - text documents, spreadsheets and presentations as **templates** (`.ott`, `.ots`, `.otp`), **flat XML** files (`.fodt`, `.fods`, `.fodp`) and **master documents** (`.odm`, `.otm`);
  - the **OpenOffice.org 1.x / StarOffice** formats (`.sxw`, `.stw`, `.sxg`, `.sxc`, `.stc`, `.sxi`, `.sti`), including their older numbered and bulleted lists and slide titles;
  - **Base databases** (`.odb`): where the data lives and the names of the tables, queries, forms and reports (table contents are not read; a Firebird database keeps its table list in its own format, so it is not shown);
  - **Math formulas** (`.odf`, `.sxm`): the formula as typed;
  - **charts and images** (`.odc`, `.odi` and templates) and old **drawings** (`.sxd`, `.std`) by their saved picture, like ODG; a flat drawing (`.fodg`) shows its text, page by page.
  - These files are also coloured by kind on the helix (documents, spreadsheets, presentations, images; Base as data).
- **ODG drawings preview** (native build): LibreOffice Draw files (`.odg`, and `.otg` templates) show the picture of the first page that LibreOffice saves inside them, in the details panel and in the preview. It is a small picture (LibreOffice keeps it at most 256 pixels across), so it looks soft when enlarged; other pages are not shown. A drawing saved without that picture says so.
- **Windows: the programs carry Helical's icon** (both builds and the setup programs). Explorer, a pinned taskbar button and the setup program now show it instead of Windows' plain program icon. Shortcuts already had it. Made by a small standard-library generator (`go run ./packaging/winicon`) from `packaging/icons`, which now also has 16, 24 and 32 px sizes.
- Coming in this beta: FTPS.

## 1.1.0-beta.2

- **Right-click opens the menu where you click** (native build). The menu is about the item under the pointer and the helix no longer spins to it first; choosing an action brings the item forward and does it. Right-click on empty space gives the folder's menu (Paste, New folder, New file). On by default; **Settings → Mouse → Right-click opens the menu where I click** switches back to the 1.0 way. The Menu key and Shift+F10 still open the menu for the front item.

## 1.1.0-beta.1 (development)

The native build is now the main Helical: from 1.1 new features go into it only, and the browser build stays as it was in 1.0 (security fixes only; it remains the build for screen-reader users).

- **Servers (SFTP) in the native build.** A **Servers** button next to ~ opens a menu of your servers (connected, from `~/.ssh/config`, used before; Disconnect, Forget) and **Connect to a server…**. Password dialog (dots, memory only), fingerprint question (only the button trusts; Enter cancels), refusal of a changed server. Browse, preview, Open, copy both ways and between servers, rename, new folder and file, delete. A server path given with `-path` opens after logging in.
- **Match my desktop theme in the native build** (Settings, Appearance): reads the accent colour from KDE Plasma, GNOME 47+, Windows or macOS, follows changes, same colours as the browser build.
- **Fixed (both builds): a grey accent colour gave a reddish background.** It now gives a neutral grey.
- The SSH libraries are now the current versions: `golang.org/x/crypto` v0.60.0 and `github.com/pkg/sftp` v1.13.13. The native build's image, text and system libraries carry the security updates from 1.0.0-rc.2 (x/image v0.48.0, x/text v0.44.0, x/sys v0.50.0). Go 1.26 or newer is needed to build.
- The native build now deletes this run's temporary copies (archives, server files) when it closes; before, it left them behind.
- The GitHub workflows install the ALSA headers the native build needs.

## 1.1.0-alpha.2 (development)

- **Servers (SFTP)**, browser build. A **Servers** button next to Home lists the hosts in `~/.ssh/config` and servers used before, and takes a new one as `name`, `user@name` or `user@name:port`. Server folders open on the helix like any folder (`sftp://name/path` in the path bar). Browse, preview, Open, **copy both ways** (this computer to the server, the server to this computer, and server to server), **rename**, **new folder**, **new file** and **delete** (asks first) all work on a server.
- **Password** asked only when needed, kept in memory until you quit or disconnect, never written to disk. SSH keys and a running ssh-agent are tried first, so a server set up for keys needs no password.
- **Fingerprint**: the first connection to a server shows its fingerprint (the same one `ssh` shows) and asks; it is then remembered in Helical's own `known_hosts`. Servers already in `~/.ssh/known_hosts` are recognised without asking. A server whose fingerprint has changed is refused.
- Uploads go to a hidden temporary name and are renamed into place only once complete and the size checked; nothing on a server is overwritten (a "(copy)" name is used, as on this computer). A dropped connection is reopened once by itself.
- Not on a server yet, and they say so: Move, Send to Zip, Flatten, playlists, folder sizes, Show in folder.
- Merged in everything from 1.0.0-beta.3 to rc.1 (click to bring forward, right-click menu, F9, F1 help, Accessibility group, rounded strand ends).
- The browser build now has its first dependencies: `golang.org/x/crypto` (SSH) and `github.com/pkg/sftp`. The native build will use the same two.
- Native build: not changed in this preview apart from the shared files; its Servers button comes in 1.1.0-beta.1.

## 1.1.0-alpha.1 (development)

- **Match my desktop theme** (browser build): a Settings checkbox, off by default. The soft background behind the helix takes its hue from the system accent colour and follows it live; buttons and the helix stay blue. Never lighter than the current blue background; ignored with High contrast or forced colours; a grey accent keeps the blue. Where the browser does not share the accent colour (some Chrome and Edge builds) the checkbox is disabled. The native build does not have it yet.
- Design for the storage-backend rework: `docs/PLAN-1.1-storage-backend.md`.

## 1.0.0-rc.2 (release candidate)

Fixes only. The native build's image, text and Windows system libraries (`golang.org/x/image`, `golang.org/x/text`, `golang.org/x/sys`) are updated past known vulnerabilities that the release check found (crashes or runaway memory on crafted TIFF, BMP, WebP and font files, and on crafted text); Ebitengine itself is unchanged. The macOS instructions now describe Privacy & Security → Open Anyway, since macOS 15 no longer offers right-click → Open for unsigned apps. The GitHub workflows install the ALSA headers the native build needs.

## 1.0.0-rc.1 (release candidate)

The feature set is frozen at this point; only fixes follow until 1.0.0. New since beta.7: the two true ends of the helix strand are rounded in both builds.

## 1.0.0-beta.7 (pre-release)

Help panel and tabs: the File actions slide-out no longer hides while help is open (the panel sits just below it); both left-hand tabs are the same size (the full height of the File actions bar, in both builds); the tab that travels with the help panel is level with the panel's top and tucked further under its edge; the version is shown, quietly, at the bottom left of the panel.

Settings: Reduce motion, High contrast and (native) Interface size are grouped under an **Accessibility** heading, which screen readers announce as a group in the browser build. The native build draws its keyboard focus ring only once a key is used (or when Settings is opened from the keyboard), as a browser does.

## 1.0.0-beta.6 (pre-release)

Keyboard focus is no longer lost when F9 hides the File actions bar or F1 hides the help panel while focus is inside them: F9 returns focus to the file list, F1 to the help tab (browser build).

## 1.0.0-beta.5 (pre-release)

Help slide-out refined in both builds: the panel sits flush with the left edge, level with its tab, and is only as tall as its text. The tab that travels with the panel is tucked under its edge, the File actions slide-out steps aside while help is open, and a quiet link to https://cstevens.ca sits at the bottom right. The File actions slide-out is a little taller: hovering (or tabbing to) a button shows what it does in a strip under the buttons instead of a tooltip over them, and Cut has a new scissors icon. The help tab sits just below the slide-out.

## 1.0.0-beta.4 (pre-release)

Help slide-out in both builds: a tab at the left edge under the File actions tab, or F1, opens a short grouped list of the shortcuts. When it is open a ghosted tab stays at the original spot and closes it, so the pointer need not move; the live tab travels with the panel. Esc closes it too.

## 1.0.0-beta.3 (pre-release)

Click an item that is not at the front to bring it forward; click the front item to open it. Right-click opens a menu of actions for the front item with their keys (the Menu key or Shift+F10 too). Alt+↑ goes up a folder. F9 shows or hides the File actions slide-out .

## 1.0.0-beta.2 (pre-release; developed as 0.13.0)

First public build, and a beta of 1.0.0. The 1.x line is local files only; SFTP, FTPS and duplicate detection are planned for 1.1 and later.

Playlists made from music in other folders now use relative paths (`../Album/song.mp3`) so they play where they are made; copy one with its music into a single folder and use Check playlist, then Fix.


Settings: a small dialog in both builds (gear next to the ? at the bottom left, or the comma key) with **Reduce motion**, **High contrast**, **Largest folder listing** (5,000 to 100,000) and, in the native build, **Interface size** (100–200%). Changes apply at once, are remembered, and **Reset to defaults** undoes them. In the browser build, use your browser's zoom for size.

## 0.12.9

The wheel is speed-sensitive in both builds: slow scrolling is gentle (one notch moves one item), fast scrolling speeds up, and a trackpad glide stays proportional. No setting.

## 0.12.8

File Details of a playlist has **Select tracks** (its files join the Select list); making a playlist now leaves only the playlist selected, not the music. **Delete** (Shift + Cut, or the Delete key; always asks first, no Trash) and **Rename** on Shift + Copy. Release checks added (`vulncheck.sh`).

## 0.12.7

Keypad + selects and keypad - unselects the item in front; Ctrl+Home goes to the home folder (both builds).

## 0.12.6

Playlists play like a song (next/back, skips what cannot play); Check playlist and Fix (saves a corrected copy: UTF-8, header, slashes, moved files found again, optional removal of missing and repeated tracks). Native build: no longer closes when the computer has no sound device.

## 0.12.5

One name dialog for New folder, New file, Rename and Playlist (optional `_yyyy-MM-dd` date, live preview of the result, shows where it will be saved, OK/Cancel); New file with a file-type list or your own extension; Rename (F2); New folder and New file are icon-only; "Move mode" button now reads "Move". Playlists are no longer always named after the folder.

## 0.12.4

Fix: Flatten on a folder that is itself a link (for example a Music folder pointing at another disk) showed an empty folder; it now lists what is inside, under the name you opened.

## 0.12.3

Accessibility baseline: the helix is mirrored as a real list for screen readers; keyboard alternatives for Shift, Ctrl and right-click (Space/Insert, Ctrl+arrows, Menu key, Move mode toggle, checksum Copy button); Enter and Space work on focused buttons; visible focus; spoken announcements; layout reflows at 200–400% zoom with a Details button; targets at least 24 px; honours reduced-motion and high-contrast. axe-core reports no violations. Native: the same keyboard alternatives and Move mode; screen readers still need the browser build.

## 0.12.2

Welcome card once a day (7-second timeout, close button) that doubles as the About, opened from a discreet ? at the bottom-left or the ? key.

## 0.12.1

Limit notice (fixed, readable by screen readers), live scan progress with Cancel for Flatten, confirmation before moving 1,000+ items. Measured: a 20,000-file Flatten scans in about 70 ms on a warm local disk and the helix stays at 60 fps (headless browser); the 20,000 cap stays.

## 0.12.0

Filter wildcards, copy folders out of archives, M3U playlists + track list, right-click copy on checksums, feature-tour video.

## 0.11.0

Cut, to Zip / Move to Zip.

## 0.10.0

Flatten.
