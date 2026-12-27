# Helical Browser Desktop — Roadmap

Living list. Current release: **1.0.0-rc.2** (release candidate for 1.0.0). Latest beta: **1.1.0-beta.2** (SFTP, theme matching, right-click where you click). In development: **1.1.0-beta.3** (FTPS, plus preview and keyboard improvements already on `next`). Order is a suggestion, not a commitment.

## Versions

- **1.0.0** is this build, now at release candidate 1.0.0-rc.2 (developed from 0.13.0 through betas 1 to 7), once it has been tested and the reported problems are fixed (see "Path to 1.0.0"). It is local files only.
- **1.1 and later** add connecting to servers and duplicate detection, in the standard way: new features raise the minor number. Suggested numbers are in "Version 1.1 plan". The maintainer chooses them.
- **2.0.0** is kept for a real breaking change (for example a change that stops saved state or command-line options from working). Nothing planned needs it.
- **Branches.** `main` carries the 1.0 line; tag `v1.0.0` there when it is ready. 1.1 work is on the `next` branch until then (from 1.1.0-beta.2, 8 Dec 2026), and merges into `main` after `v1.0.0`; from then a `release/1.0` branch is cut only if 1.0 needs a fix while 1.1 is unfinished. Fixes made there are merged into `main`. Both builds share Go files, and each shared file must stay identical across both modules.

Helical is meant to be **quick, visual and fun**. We serve the person using it, not a feature count.

## The two builds (decided 7 Dec 2026)

- **1.0.0 final ships both builds,** exactly as tested in 1.0.0-rc.2. Nothing new goes into 1.0.
- **From 1.1, new work goes into the native build only.** It is the base for replacing Dolphin. The rule "every feature goes into both builds" ends with 1.0.
- **The browser build stays in the repository, frozen at 1.0:** security fixes only, tests kept running (the shared code it contains is tested there). It remains the build for screen-reader users, since the native window cannot offer a screen reader a list. Retiring it completely is a later decision.
- So in 1.1: SFTP's Servers button and dialogs are built natively (the browser-build SFTP of 1.1.0-alpha.2 stays an unreleased preview); "Match my desktop theme" needs a native version.

## Rules every feature must pass

1. **Who is this for, and what goes wrong without it?** If we can't name the person and the problem, it waits.
2. **A setting is a design failure.** Prefer one good default. Add a setting only for a real trade-off (limits, security choices).
3. **Invisible until needed.** No permanent clutter. Connections, for example, appear only once someone has used them.
4. **Everything is built twice.** Browser and native parity is a real cost; a feature must earn it.
5. **Each dependency is a long-term commitment** to keep patched. Fewer is better.
6. **Stay fast and fun.** If it slows the helix or startup, it doesn't ship as-is.

## Path to 1.0.0 (the 1.x line)

What the beta already has: flatten notice and limit, accessibility baseline, Settings, Select tracks, Ctrl+Home, speed-sensitive wheel, playlists, Delete and Rename. To reach 1.0.0:

1. Fix the reported problems: the first-run "infinite loop / corrupt UI" report (not reproduced yet), Unflatten (works on Linux; needs the reporter's build, system and symptom), and the native build's startup sluggishness (suspected Nouveau/NVK driver; unconfirmed).
2. Run the Windows and macOS programs and installers on real machines (never run by the author of the code so far).
3. Check with a real screen reader (never done) and fix what it finds.
4. Rebuild with the current Go release and run `vulncheck.sh` clean (or let CI do it).
5. `v1.0.0-rc.1` is the release candidate (the feature set is now frozen; only fixes follow). Publish it as a pre-release, collect reports from real machines, fix what they find in further release candidates, then tag `v1.0.0`.

The table below is the original plan. Rows 4, 4b, 5, 8, 9 and 10 now belong to 1.1 and later (see "Version 1.1 plan"); rows 1 to 3, 6 and 7 are done.

| # | Feature | Notes |
|---|---------|-------|
| 1 | **Flatten measurement and limit notice** | Time 1k / 20k / 200k-file trees first, then set a sensible Flatten cap. When a limit is hit, show a plain banner in a fixed place, e.g. *"Showing the first 20,000 items, Flatten stopped here."* Also announced to screen readers. Live "scanned N files…" with Cancel during long scans. Warn before Select-all on very large views. |
| 2 | **Accessibility baseline** (browser build done in 0.12.3; in-app reduce-motion, contrast and scale arrive with item 3) | Accessible list mirror of the canvas helix, keyboard parity for Shift/Ctrl/right-click features, visible focus, real accessible names, honour OS reduced-motion / contrast / zoom. Target WCAG 2.2 AA for the browser build. Mostly automatic, few new options. |
| 3 | **Minimal Settings pop-up** (done in 0.13.0) | A modal dialog (not a slide-out) from a gear button in a fixed place. Only what is needed: reduce motion, contrast, UI scale, the limits. |
| 4 | **SFTP, full featured** (wanted, confirmed by Cameron 29 Nov) | Connect, browse, preview, copy in and copy out first; then rename, delete, new folder, new file and move on the server, each with verification. Needs the storage-backend refactor underneath. Open decision (rule 5): SFTP needs an SSH library (`golang.org/x/crypto/ssh` and `github.com/pkg/sftp`), so the browser build stops being standard-library-only; decide and record that before starting. Details below. |
| 4b | **FTPS, full featured** (wanted, confirmed by Cameron 29 Nov) | Explicit TLS (the normal kind) and implicit TLS, read and write, on the same storage backend as SFTP, after SFTP has proved it. The certificate is always checked (a changed or untrusted certificate is a hard stop with a clear message, never silently accepted). Open decision: write a small FTP client on the standard library's `crypto/tls`, or adopt a maintained library. Plain, unencrypted FTP is **not** part of this row (see row 10). |
| 5 | **Minimal connections entry point** | A small "Connect to server…" control plus a list of open connections, so you can leave a server and come back (see below). Appears only once a connection exists, per rule 3. A fuller Places slide-out stays for later. |
| 6 | ~~Playlist: add its tracks to the Select list~~ | Done in 0.12.8 as **Select tracks**, brought forward at Cameron's request. |
| 7 | ~~Key to return to the home folder~~ | Done in 0.12.7 as Ctrl+Home (Shift+Home keeps extending the selection). |
| 8 | **De-duplicate a folder tree** | Find files with identical content under a folder. Groups by size first, then a checksum, so only same-size files are read. Shows each group with where every copy lives, and never deletes: you choose which copies to keep, they go on the Select list, and Move to Zip or Cut + Paste (Helical's only ways to remove originals) do the rest. Open points: treat hard links to one file as one copy, skip symlinks, reuse the Flatten limits, show progress and allow cancel on big trees, and a byte-by-byte check before anything is called a duplicate. Browser and native both. Asked for by Cameron; start with a design pass after SFTP.
| 9 | **Offer to jump to a path on the clipboard** (idea) | When the app regains focus and the clipboard holds a valid path, offer to go there, including `sftp://` once SFTP exists. Cameron's thought, not yet a commitment. Concerns to settle first: the browser only reads the clipboard after a permission prompt and a user gesture, so "on focus" is not possible there without nagging; reading the clipboard unasked is a privacy cost and against "invisible until needed"; Ebitengine has no clipboard access, so native needs a new dependency (rule 5); and FTP is parked and WebDAV is not planned, so only local and SFTP paths could work. A smaller alternative to weigh: a "Go to…" box (Ctrl+L) where you paste a path, which needs no clipboard permission and also serves typed paths. Decide after SFTP.
| 10 | **WebDAV and plain FTP** (maybe, down the road) | More remote backends once SFTP and FTPS have proved the storage layer. Only if someone has a real need. WebDAV covers many NAS boxes and cloud drives; plain FTP is old and unencrypted, so it would stay off by default, with FTPS (row 4b) the way in. Each is another protocol to keep patched (rule 5) and to build twice (rule 4). Not schedule **Reminder for Cameron when we get here:** plain FTP sends passwords and files unencrypted, so it stays off by default; turning it on needs a deliberate step and a clear warning, and FTPS is the preferred way in. Also weigh the cost of another protocol to patch and build twice, and FTP's passive/active quirks behind routers. |

## Version 1.1 plan (after 1.0.0)

This work does not hold up 1.0.0, and 1.0.0 does not wait for it.

Suggested order (the maintainer chooses the numbers; change the order if you like):

| Version | Contents | Status |
|---|---|---|
| 1.1.0-alpha.1 | Match my desktop theme (browser build). | Done. |
| 1.1.0-alpha.2 | **SFTP in the browser build**: Servers button, password (memory only), fingerprint check, browse, preview, Open, copy both ways (also server to server), rename, new folder and file, delete with confirmation. The rc.1 changes merged in. | Done (this build). Tested against a loopback server in the tests and a real OpenSSH 9.6 server here; not yet against a Raspberry Pi. |
| 1.1.0-beta.1 | The same SFTP in the **native build** (Servers menu, password and fingerprint dialogs drawn in the native UI), and Match my desktop theme in the native build. | Done. Tested against a real OpenSSH 9.6 server in a virtual screen; not yet against a Raspberry Pi. |
| 1.1.0-beta.2 | **Right-click opens the menu where you click** (native): about the item under the pointer, no spin; folder menu on empty space; Settings → Mouse switch for the 1.0 way, on by default. | Done. Tested in a virtual screen: menu on a side item, Rename on it, empty space, switch off and on, saved. |
| 1.1.0-beta.3 | **FTPS** (explicit TLS; certificate always checked), on the same server path pattern. Library: `github.com/jlaffaye/ftp`, tested against vsftpd with `require_ssl_reuse`; own client only if that fails. Plain FTP: not supported. **Anonymous login** too (Cameron, 14 Dec: "more rare, but still important"): a "No account (anonymous)" choice in the connect box signs in as `anonymous` with no password asked for; still over TLS with the certificate checked, and read-only unless the server allows writing. "Remember password" in the system keyring (KWallet, GNOME Keyring, Windows Credential Manager, macOS Keychain), opt-in, is a candidate here. | Built on `next` (14 Dec): explicit and implicit TLS, account and anonymous, certificate always checked; TLS 1.3 where offered; transfers resume the login's session (tickets; session-ID-only servers still refuse). Tested against vsftpd. Self-signed certificates: trusted on first use by fingerprint, as for SSH (Cameron, 14 Dec); a changed one is refused. Keyring not done. |
| 1.1.0-beta.N | **Send by E-mail** in the F9 slide-out (Cameron, 2 Dec): hands the files to the system mail program with them attached (Linux `xdg-email --attach`; Windows Simple MAPI; macOS share sheet). Several files or a folder are zipped first. Fallback that always works: make the zip, show it in its folder, and say "attach this to your email" (covers webmail and the new Outlook for Windows, which does not support MAPI). Warns above about 20 MB (common mail limits; to be checked when built). No built-in mail sending (no SMTP server, no stored mail password). | Planned, after SFTP and FTPS. |
| 1.1.0-beta.N | **Duplicate detection and reporting** (row 8). | Planned. |
| 1.1.0-beta.N | **Preview gaps** (native; Cameron, 10 Dec: after FTPS, no rushing). Markdown, text, CSV and TSV already preview (checked 10 Dec); the drawer starts closed (P or the tab). Missing: (1) code, data and settings files (JSON, XML, YAML, TOML, INI, .conf, HTML, CSS, .sh, .py, .go, .js, SQL…) close the drawer, though the plain-text preview already exists: add them to `docKinds` as text; (2) files with no extension (README, LICENSE, Makefile, dotfiles): preview when the first few KB look like UTF-8 text with no NUL bytes; (3) monospaced text for code and logs; (4) bold and italic in the native Markdown preview: parsed (`run.B`, `run.I`) but drawn plain; needs bold and italic font faces, so check the font set first. (5) **HTML as a readable page** (Cameron, 15 Dec): `.html`/`.htm` shown like a document (headings, paragraphs, lists, tables, quotes, code; scripts, styles and pictures left out; links as plain text, never followed or loaded), with Text giving the source; standard library only (a small tag reader, no browser engine). 1, 2 and 3 are about a day; 4 depends on fonts; 5 about a day. | 1, 2 and 3 done in 1.1.0-beta.3 (16 Dec, with Open asking before running a script, Shift+Open, Run in a terminal or quietly, Settings → Also show as text). 4 and 5 planned. |
| 1.1.0-beta.N | **Old Office files: .xls preview** (native; Cameron, 11 Dec: after the preview gaps). XLSX, XLSM and ODS already preview (checked 11 Dec). Excel 97–2003 `.xls` is a binary format (BIFF8 records inside an OLE2 compound file), so it needs its own reader: the compound-file container, then the sheet list, shared strings and cell records (text, numbers, dates, saved formula results). Standard library only, about 500–700 lines plus tests; no third-party reader (the known Go ones look unmaintained, rule 5). Cached values only, as for XLSX: formulas never recalculated, macros never run. The same container reader later opens the door to old `.doc` and `.ppt`. | Planned. |
| 1.1.0 | The above, tested on real machines, `vulncheck.sh` clean. | |

**How SFTP was built (decided 4 Dec).** Not the full storage-backend rework planned in `docs/PLAN-1.1-storage-backend.md`. Server folders are a path type of their own, `sftp://name/path`, handled the way archive paths already are: each operation checks for it and takes its own branch, and everything on this computer runs exactly the code it ran before. This was smaller and safer (no behaviour drift in local copying, Flatten or Delete) and could be tested end to end in one go. The rework is still the right step if a third or fourth kind of location arrives; FTPS can follow the same pattern.

Not on a server yet (each says so plainly when tried): Move (Cut + Paste), Send to Zip, Flatten, playlists, folder sizes in the statistics, and Show in folder. Copy then Delete does what Move would.

### Theme-matched background (wanted for 1.1, requested 30 Nov)

**What:** the soft gradient behind the helix takes its colour from the user's desktop theme (the accent colour, and light or dark scheme) and follows it on the fly when it changes (when the option is on). **The functional parts stay as they are, themed blue:** buttons, focus rings, selection, the helix and its labels. Only the background gradient changes.

**Rules it has to meet.**
- **It can be switched on and off** in Settings (done: browser, 1.1.0-alpha.1): a checkbox, "Match my desktop theme" (Cameron's requirement, 30 Nov). This is a deliberate exception to rule 2: it is a matter of taste, so a choice is right, but it is the *only* setting this feature adds (no colour pickers). It is **off by default**, so the look people have today does not change when they update; switching it on follows the system live. Reset to defaults, and a system that gives no theme, both mean today's blue. It is saved with the other Settings (one more yes/no value; the zero value is off, so old state files need no change).
- Text stays readable. The gradient is *derived* from the accent: its lightness and saturation are held in a dark band so the white text and the blue controls keep their contrast (checked with the same axe and contrast checks as now). A pale or neon accent is darkened, not used as is, and a grey or white accent (no hue) keeps today's blue. Built so each gradient stop is never lighter than today's blue stop, so text contrast can only stay the same or improve.
- The system's own contrast and forced-colours settings win: with those on, the theme is ignored.
- A full light theme (dark text on a pale background) is **not** part of this item; it would restyle everything. A light-scheme desktop gets the same dark-band gradient tinted by its accent. A true light theme is a separate decision.

**How hard it is, by build** (found by research on 30 Nov; Windows and macOS are from general knowledge and must be checked when built):

| Build | How the theme is read | Notes |
|---|---|---|
| Browser | CSS `AccentColor` and `prefers-color-scheme`. The scheme changes fire events, so it follows live. | **Built in 1.1.0-alpha.1.** Feature-detected: Firefox (103+) and Safari (16.5+) support `AccentColor`; the caniuse table lists Chrome and Edge as "disabled by default", though the Chromium 153 build used for testing here did support it. Where it is missing the checkbox is disabled and says why. An accent change fires no event, so it is re-read every two seconds while the window is visible, and on focus. |
| Native, Linux | The freedesktop settings portal (`org.freedesktop.appearance`: `accent-color` and `color-scheme`, with a change signal). | Needs a D-Bus connection: either a small dependency (rule 5) or running `gdbus` as a helper. Not every desktop offers the accent key yet. KDE is the one on the author's machine and should be checked there. |
| Native, Windows | The registry / DWM accent colour and the light-dark setting. | Needs a small Windows registry dependency (`golang.org/x/sys`, already in the module graph). Cannot be run here. |
| Native, macOS | The system accent colour via Cocoa. | Needs cgo calls on the build that is already cgo. Cannot be run here. |

**Suggested order:** the browser build first (small, shippable alone, and it makes the design decisions visible); then native Linux; then Windows; then macOS, each only once someone can run and check it. It can ship in a 1.1.x release ahead of the server work.

Before 1.1.0 work starts, Cameron decides: the SSH library dependency, the FTPS client choice, whether passwords are ever saved (default: never), and which servers can be used for real testing (this sandbox cannot reach real servers; it tests against loopback servers it runs itself).

### Connection behaviour for 1.1

- **Navigate away and return.** A connection stays open while the app is open. Leave for a local folder (or another server) and come back without logging in again.
  - Sessions are kept per connection, with keep-alives (SSH keep-alive).
  - Credentials stay in memory for the app session, so returning never re-prompts. Nothing is written to disk unless you opt in later.
  - The last folder and its listing are remembered per connection, so Back is instant.
  - If the link drops, reconnect automatically once, then show a plain notice with a Reconnect button.
  - Disconnect is always visible; all connections close when the app exits.
- **SFTP sign-in:** password, key file (+ passphrase) and ssh-agent. Host-key prompt on first connect (fingerprint shown); a changed key is a hard stop. Never skips verification.
- **Copy in and copy out.** Copy out (server to your computer) and copy in (your computer to the server) both work. Rules carry over from local copying: nothing is ever overwritten (a "(copy)" name is used instead), data goes to a temporary name and is renamed only when complete, and the upload size is checked afterwards. A failed or cancelled transfer leaves no half-file behind where possible.
- **Staged, not dropped:** the first SFTP release does copy in and copy out only. Cut / Move, Move to Zip, delete, rename, new folder and new file on a server follow straight after (Cameron wants full-featured SFTP and FTPS). Removing an original over a network is the riskiest thing to get wrong, so each of those ships with the same verification rules as local Delete (Delete asks first, no Trash, links never followed) and a size check after any move.
- **Remote always looks remote:** connection name and protocol in the breadcrumb, a persistent marker while on a server.
- **Raspberry Pi note:** `raspberrypi.local`-style names depend on the operating system resolving mDNS; an IP address always works.

## Replace Dolphin (from 1.2; agreed 7 Dec 2026)

Goal: Helical becomes Cameron's everyday file manager on Kubuntu in place of Dolphin. It does not need to look or work like Dolphin; it must be **at least as usable**. The native build is the base for this (the browser build depends on a Chromium window and a local server).

Already there or better: browse, previews (wider than Dolphin's), archives without Ark, folder statistics, checksums, Flatten, playlists, filter, hidden files, multi-select, type-to-jump, right-click menu, Copy/Cut/Paste, Rename, New folder/file, Delete with confirmation, servers over SFTP (1.1).

| Order | Feature | Notes |
|---|---|---|
| About March 2027 | **macOS releases again** (Cameron, 27 Dec: macOS left out of 1.0 and for now) | Once Cameron's MacBook is running: build on a Mac (or GitHub's macOS machines when they are available), install from the installer, browse, preview, quit; then put the `native-macos` jobs back in `release.yml` and `ci.yml` (removed 27 Dec; see git history) and stop removing the browser build's macOS files in the package step. The code, build-script branches and `packaging/macos-*.command` were kept. |
| 1.1.1 or 1.2.0 | **Media keys** (Cameron, 25 Dec: "later, way later") | Play/pause, next and previous from the keyboard's media keys, for a playlist or a selection of songs (as Shift+Space and Shift+→/←). Linux first: register as an MPRIS player over D-Bus, which also shows Helical in KDE's media widget and lock screen; needs `github.com/godbus/dbus/v5` (BSD, pure Go), added by Cameron with `go get`. Windows (focused window is easy; in the background needs the system media controls) and macOS (Apple's media framework) are bigger, separate steps. |
| 1.2 first | **Helix / List switch** | Header switch **Helix \| List**, Ctrl+1 / Ctrl+2 (Dolphin uses Ctrl+1–3 for its view modes). List = details table: Name, Size, Modified, Type; click a header to sort (this delivers sort options). Same cursor, selection, filter, panel, F9, F1. Both builds. **Open:** click behaviour in the list (suggested: single click selects, double-click/Enter opens) and remembered globally or per folder (suggested: global first). Later: Ctrl+3 icon grid with thumbnails. |
| 1.2 | **Trash and Restore** | Linux: freedesktop Trash spec (plain files, no library). Windows: system call. macOS: awkward without cgo. Delete for good stays available (Shift+Delete), still asks. |
| 1.2 | **Undo** the last operation | Paste, Move, Rename, New, Trash. |
| 1.2 | **Typed location bar** | Type or paste a path (Dolphin: Ctrl+L). Also accepts sftp:// paths. |
| 1.2 | **Open terminal here**, **Open With** | An embedded terminal panel is not planned. |
| 1.3 | **Places**: bookmarks and devices, with mounting | Linux mounting via UDisks (`udisksctl` first; D-Bus properly later). |
| 1.3 | **Search** below the current folder | By name first; content later. |
| 1.3 | **Properties** | Permissions, owner, dates. |
| 1.4 | **Send to** (instead of drag and drop) | In the F9 slide-out: a folder (Places, recent destinations, Choose…), a drive, a server, Zip (exists), E-mail (planned), a program (Open With). Drag and drop is **not** planned (Cameron, 7 Dec: "overrated"). |
| 1.4 | **Copy files to the system clipboard** | Agreed 7 Dec. Helical's Copy also puts the files on the system clipboard the standard way, so Paste in Dolphin, file dialogs and mail programs works. Linux: `text/uri-list` (plus the GNOME/KDE variants) via `wl-copy` or `xclip`; Windows: the standard file-list format; macOS: to be worked out. |
| 1.4 | **Default file manager** | Default for folders (`inode/directory`) and answer the desktop's `org.freedesktop.FileManager1` requests, so other programs' "Show in folder" opens Helical. |
| Later | Tabs and split view; batch rename; extract to folder and more compress formats; thumbnails on the helix; tags/ratings; Git status; SMB and phones (MTP); act as administrator. | |

Key clash to settle before 1.2: Dolphin uses F9 for Places, F11 Information, F7 Folders, F4 Terminal, F3 Split; Helical uses F9 for File actions.

## Version 1.8 (far out, undecided)

Wanted eventually; the value is still being weighed, so nothing here is committed.

| Feature | Notes |
|---------|-------|
| **ePub preview** | An ePub is a zip of XHTML, so the standard library can read it. Title, author and cover in the details panel; chapter text in the preview drawer as plain text (no dependency). Browser build could show chapters in a sandboxed frame. A preview, not a full reader: heavily styled or fixed-layout books get a basic view. Whether it earns its place is the open question. |
| **Wider image formats** | TIFF: done in 1.1.0-beta.3 (native, `golang.org/x/image/tiff`, no new dependency; JPEG-in-TIFF not read). Camera RAW (CR2, NEF, ARW, DNG) by extracting the embedded JPEG preview. HEIC/HEIF only if a dependency is justified: no pure-Go decoder exists, and it would break the stdlib-only browser build. JPEG XL skipped until Go support matures. |

## After that, if it proves useful

| Feature | Notes |
|---------|-------|
| **Places slide-out** with saved connections | Fuller version of the 0.13 entry point: saved profiles, "Remember" in the OS keystore (opt-in). |
| **Cut / Move, rename, delete, new folder and file on remote** | Wanted. Copy in and out ship first; these follow straight after, with verification. |
| **Optional sounds** | Short, quiet, off by default, never the only signal. Only after the limit banner exists. |

## Parked — build when someone needs it

- Built-in **SMB** client (and network discovery); first confirm UNC / mounted shares already work.
- **Plain FTP** (with a plain-FTP warning), if a need appears. Anonymous login over FTPS is part of beta.3 (14 Dec). FTPS is no longer parked: it is row 4b. The plan is in the plan document.
- **WebDAV**. Stays parked (Cameron, 11 Dec 2026: painful to support in practice). It is still common on Nextcloud and NAS boxes; revisit only if a real need appears. Would be standard library only (HTTP), under Servers like SFTP and FTPS.
- **OneNote (`.one`) preview** (Cameron asked, 11 Dec). Parked: a deep, versioned binary format (MS-ONESTORE); text alone would be a large reader, there is no saved picture to show, no known Go library, and most notebooks now live in OneDrive rather than as local files. OneNote can export pages to PDF, which already previews.
- LibreOffice optional **"Rendered"** mode for Office documents (agreed earlier; optional extra, Page | Rendered | Text, only when `soffice` is installed).
- Native-build form widgets for connections and settings (decide with the browser build proven first).
- Connection-aware transfer queue (pause/resume, retry); server-side checksums.

## Done recently

- 1.0.0-rc.1 — release candidate: the beta.7 feature set, plus rounded ends on the helix strand in both builds. Feature freeze: from here only fixes go into 1.0.
- 1.0.0-beta.7 — help panel and tabs refined (actions bar stays visible, both tabs the same size, tab level with the panel, version shown quietly bottom left); Settings groups Reduce motion, High contrast and Interface size under an Accessibility heading, and the native focus ring shows only once a key is used.
- 1.0.0-beta.6 — keyboard focus no longer lost when F9 or F1 hides the panel it was in (browser build).
- 1.0.0-beta.5 — help slide-out refined: the panel sits flush left, level with its tab, only as tall as its text; the tab that travels with it is tucked under its edge; the File actions slide-out steps aside while help is open; a quiet link to https://cstevens.ca at the bottom right. File actions slide-out: button descriptions show in a strip under the buttons instead of a tooltip, new scissors icon for Cut.
- 1.0.0-beta.4 — **help slide-out** in both builds: a tab at the left edge under the File actions tab (or **F1**) opens a short, grouped list of shortcuts; when open, a ghosted tab stays at the original spot to close it and the live tab travels with the panel's edge.
- 1.0.0-beta.3 — **click to bring forward, click again to open**; **right-click menu** of actions for the front item with their keys (Menu key / Shift+F10 too); **Alt+↑** goes up; **F9** shows or hides the File actions slide-out. Both builds.
- 1.0.0-beta.2 (developed as 0.13.0) — **Settings** (roadmap item 3) in both builds: reduce motion, high contrast, largest folder listing, and interface size in the native build (the browser build leaves size to the browser's zoom). Gear at the bottom left or the comma key; applies at once, remembered, Reset to defaults. Full-featured SFTP and FTPS added to the roadmap as wanted.
- 0.12.9 — the wheel is speed-sensitive in both builds: slow scrolling is gentle (one notch moves one item), fast scrolling speeds up, and a trackpad glide stays proportional. No setting.
- 0.12.8 — File Details of a playlist has **Select tracks** (its files join the Select list); making a playlist now leaves only the playlist selected, not the music. **Delete** (Shift + Cut, or the Delete key; always asks first, no Trash) and **Rename** on Shift + Copy. Release checks added (`vulncheck.sh`).
- 0.12.7 — keypad + selects and keypad - unselects the item in front; Ctrl+Home goes to the home folder (both builds).
- 0.12.6 — playlists play like a song (next/back, skips what cannot play); Check playlist and Fix (saves a corrected copy: UTF-8, header, slashes, moved files found again, optional removal of missing and repeated tracks). Native build: no longer closes when the computer has no sound device.
- 0.12.5 — one name dialog for New folder, New file, Rename and Playlist (optional `_yyyy-MM-dd` date, live preview of the result, shows where it will be saved, OK/Cancel); New file with a file-type list or your own extension; Rename (F2); New folder and New file are icon-only; "Move mode" button now reads "Move". Playlists are no longer always named after the folder.
- 0.12.4 — fix: Flatten on a folder that is itself a link (for example a Music folder pointing at another disk) showed an empty folder; it now lists what is inside, under the name you opened.
- 0.12.3 — accessibility baseline: the helix is mirrored as a real list for screen readers; keyboard alternatives for Shift, Ctrl and right-click (Space/Insert, Ctrl+arrows, Menu key, Move mode toggle, checksum Copy button); Enter and Space work on focused buttons; visible focus; spoken announcements; layout reflows at 200–400% zoom with a Details button; targets at least 24 px; honours reduced-motion and high-contrast. axe-core reports no violations. Native: the same keyboard alternatives and Move mode; screen readers still need the browser build.
- 0.12.2 — welcome card once a day (7-second timeout, close button) that doubles as the About, opened from a discreet ? at the bottom-left or the ? key.
- 0.12.1 — limit notice (fixed, readable by screen readers), live scan progress with Cancel for Flatten, confirmation before moving 1,000+ items. Measured: a 20,000-file Flatten scans in about 70 ms on a warm local disk and the helix stays at 60 fps (headless browser); the 20,000 cap stays.
- 0.12.0 — filter wildcards, copy folders out of archives, M3U playlists + track list, right-click copy on checksums, feature-tour video.
- 0.11.0 — Cut, to Zip / Move to Zip.
- 0.10.0 — Flatten.

## Release checks

Every release runs, in this order: `go vet` and the tests for both builds, then `./vulncheck.sh` (Go's govulncheck on both programs, for Linux and Windows, and on the finished binaries). `build-installers.sh` runs the vulnerability check itself and stops on a finding; `-k` skips it and must be mentioned in the release notes. A finding is usually fixed by building with a newer Go (the binaries carry the standard library of the Go that built them) or by updating Ebitengine / x/image. Needs network access to vuln.go.dev.
