# Changelog

All notable changes, newest first. The same list is kept in `ROADMAP.md` under "Done recently". Versions before 0.10.0 were prototypes and are not listed.

## 1.0.0-rc.7 (release candidate)

- **macOS left out of 1.0** (Cameron, 27 Dec): releases are for Windows and Linux. The macOS programs were never run on a real Mac, and GitHub's macOS machines were unavailable for days (rc.6 could not be built). The release workflow no longer builds or packages macOS, and the CI no longer compile-checks it; the macOS code, build script branches and installer scripts stay, for when it can be tested on a real Mac (about March 2027). rc.6 was tagged but never published; rc.7 is rc.6 with this change.

## 1.0.0-rc.6 (release candidate)

- **Fix: an idle window no longer keeps a processor busy** (native build, Linux; Cameron, 25 Dec: Helical was his busiest program at 68% of a thread). On Linux the window stays on steady vsync (changing the frame mode flashed the window on KWin), and it painted the whole helix every frame even when nothing moved. Now, while nothing moves, it repeats the last picture: any input or anything busy (loading, counting, music, a toast, an open menu, a text box) paints again at once and for 600 ms after, and one picture a second is painted anyway. Other systems already dropped to render-on-demand when idle; `-save-power` still does that on Linux.

## 1.0.0-rc.5 (release candidate)

- **A real answer instead of "permission denied"** (native build, Linux; Cameron, 21 Dec): before Paste, Zip, New folder, New file or Rename writes into a folder, Helical checks that it can, and if not says why and what to do. *Nothing is mounted* at a folder under /mnt, /media or /run/media: it says the folder is an empty one on the main disk, and when a drive of that name is mounted somewhere else, says where with a **Go there** button (and, when /etc/fstab mounts it at the first place, how to use that). *A read-only drive*: says so, with the usual causes. *A folder or drive that belongs to someone else*: for FAT32, exFAT and NTFS drives, the uid=/gid= mount options to add; for other drives the `sudo chown` command; for system folders, to choose one in your home folder. *Your own read-only folder*: the `chmod u+w` command. Items skipped during a copy now say *too big for this drive (FAT32 holds up to 4 GB)*, *the drive is full*, *the drive is read-only* or *this drive does not accept that name* instead of the system's wording.

## 1.0.0-rc.4 (release candidate)

- **Fix: folder counts follow files moved in or out** (both builds; Cameron, 19 Dec): the size and file count shown for a folder came from a scan kept for up to 10 minutes, so after files were moved to or from a folder (in Helical or elsewhere) returning to it could show the old numbers. Each kept scan now remembers the folder's own modified time and is read again when that has changed.
- **F5 refreshes the open folder** (native build): it is listed again and every folder below it is re-counted from the disk, which also catches a file that only changed size. Help lists it. (In the browser build F5 already reloads the page.)

## 1.0.0-rc.3 (release candidate)

- **Fix: the window opens wholly on one screen** (native build; Cameron's report of 11 Dec): a window saved on a big screen and reopened across a narrower one was squeezed by the window manager while Ebitengine kept drawing for the saved size, leaving a black strip and a cut-off bottom. The saved window is now fitted inside the screen that holds most of it (Linux: X11 RandR gives each screen's real place and size, rotation included; elsewhere it is kept within the size of the screen it opens on), Ebitengine is told the window's real size once it is open, and the size saved is the real one.

- **Safety: Open no longer hands more script types to the system** (both builds): `.py`, `.pyw`, `.rb`, `.pl`, `.php`, `.lua`, `.tcl`, `.bash`, `.zsh`, `.fish` and other script, program and installer types (`.appimage`, `.run`, `.bin`, `.jnlp`…) joined the list Open refuses to pass on, as `.sh`, `.ps1`, `.bat` and `.exe` already were. On Windows with Python installed, opening a `.py` ran it.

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
