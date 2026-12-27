# Helical Browser Desktop — Roadmap

Living list. Current release: **1.0.0-rc.7** (release candidate for 1.0.0). Order is a suggestion, not a commitment.

## Versions

- **1.0.0** is this build, now at release candidate 1.0.0-rc.7 (developed from 0.13.0 through betas 1 to 7), once it has been tested and the reported problems are fixed (see "Path to 1.0.0"). It is local files only.
- **1.1 and later** add connecting to servers and duplicate detection, in the standard way: new features raise the minor number. Suggested numbers are in "Version 1.1 plan". The maintainer chooses them.
- **2.0.0** is kept for a real breaking change (for example a change that stops saved state or command-line options from working). Nothing planned needs it.
- **Branches.** `main` carries the work. Tag `v1.0.0` when it is ready. Then 1.1 work continues on `main`, and a `release/1.0` branch is cut only if 1.0 needs a fix while 1.1 is unfinished. Fixes made there are merged into `main`. Both builds share Go files, and each shared file must stay identical across both modules.

Helical is meant to be **quick, visual and fun**. We serve the person using it, not a feature count.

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

| Version | Contents | Why this order |
|---|---|---|
| 1.1.0-alpha.N | Storage-backend rework (local disk, archives behind one interface), no new features. Existing tests must pass unchanged. | The risky foundation, proven on its own before anything depends on it. |
| 1.1.0 | **SFTP, full featured**: connect, browse, preview, copy in and out, then rename, delete, move, new folder and file, each verified. Host-key prompt. Session-only passwords. Connection list. Needs an approved SSH library decision. | Cameron's top priority protocol. |
| About March 2027 | **macOS releases again** (Cameron, 27 Dec: macOS left out of 1.0) | Once Cameron's MacBook is running: build on a Mac (or GitHub's macOS machines when they are available), install from the installer, browse, preview, quit; then put the `native-macos` jobs back in `release.yml` and `ci.yml` (removed in rc.7; see git history) and stop removing the browser build's macOS files in the package step. The code, build-script branches and `packaging/macos-*.command` were kept. |
| 1.2.0 | **FTPS, full featured** (explicit and implicit TLS, certificate always checked). Decide: own client on `crypto/tls` or an adopted library. | After SFTP has proved the backend design. |
| 1.3.0 | **Duplicate detection and reporting** (row 8): same size first, then checksum; groups with where each copy lives; never deletes by itself. Reports can be saved. Runs on local folders first; remote folders only if hashing over the network proves acceptable. | Local-only and low-risk, so it can move ahead of FTPS on request. |

### Theme-matched background (wanted for 1.1, requested 30 Nov)

**What:** the soft gradient behind the helix takes its colour from the user's desktop theme (the accent colour, and light or dark scheme) and follows it on the fly when it changes (when the option is on). **The functional parts stay as they are, themed blue:** buttons, focus rings, selection, the helix and its labels. Only the background gradient changes.

**Rules it has to meet.**
- **It can be switched on and off** in Settings: a checkbox, "Match my desktop theme" (Cameron's requirement, 30 Nov). This is a deliberate exception to rule 2: it is a matter of taste, so a choice is right, but it is the *only* setting this feature adds (no colour pickers). It is **off by default**, so the look people have today does not change when they update; switching it on follows the system live. Reset to defaults, and a system that gives no theme, both mean today's blue. It is saved with the other Settings (one more yes/no value; the zero value is off, so old state files need no change).
- Text stays readable. The gradient is *derived* from the accent: its lightness and saturation are held in a dark band so the white text and the blue controls keep their contrast (checked with the same axe and contrast checks as now). A pale or neon accent is darkened, not used as is.
- The system's own contrast and forced-colours settings win: with those on, the theme is ignored.
- A full light theme (dark text on a pale background) is **not** part of this item; it would restyle everything. A light-scheme desktop gets the same dark-band gradient tinted by its accent. A true light theme is a separate decision.

**How hard it is, by build** (found by research on 30 Nov; Windows and macOS are from general knowledge and must be checked when built):

| Build | How the theme is read | Notes |
|---|---|---|
| Browser | CSS `AccentColor` and `prefers-color-scheme`. The scheme changes fire events, so it follows live. | `AccentColor` works in Firefox (103+) and Safari (16.5+). **In Chrome and Edge it is currently disabled by default**, so there the accent is unavailable and the background stays blue until that changes. Browsers may also return a fixed value to limit tracking. An accent change fires no event, so it is re-read when the window gets focus. Small job. |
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

## After that, if it proves useful

| Feature | Notes |
|---------|-------|
| **Places slide-out** with saved connections | Fuller version of the 0.13 entry point: saved profiles, "Remember" in the OS keystore (opt-in). |
| **Cut / Move, rename, delete, new folder and file on remote** | Wanted. Copy in and out ship first; these follow straight after, with verification. |
| **Optional sounds** | Short, quiet, off by default, never the only signal. Only after the limit banner exists. |

## Parked — build when someone needs it

- Built-in **SMB** client (and network discovery); first confirm UNC / mounted shares already work.
- **Plain FTP and anonymous FTP** (with a plain-FTP warning), if a need appears. FTPS is no longer parked: it is row 4b. The plan is in the plan document.
- **WebDAV**.
- LibreOffice optional **"Rendered"** mode for Office documents (agreed earlier; optional extra, Page | Rendered | Text, only when `soffice` is installed).
- Native-build form widgets for connections and settings (decide with the browser build proven first).
- Connection-aware transfer queue (pause/resume, retry); server-side checksums.

## Done recently

- 1.0.0-rc.7 — macOS left out of 1.0 (Windows and Linux only) until it can be tested on a real Mac, about March 2027; rc.6 was never published.
- 1.0.0-rc.6 — an idle window no longer keeps a processor busy (native, Linux): it repeats the last picture until something changes.
- 1.0.0-rc.5 — Helical says why it cannot write to a folder and what to do (native, Linux): nothing mounted (with Go there), read-only drive, owner, permissions; clearer reasons for skipped items.
- 1.0.0-rc.4 — folder counts follow files moved in or out (both builds); F5 refreshes the open folder (native).
- 1.0.0-rc.3 — the window opens wholly on one screen (native; the black strip and cut-off bottom with two screens of different sizes); Open refuses more script and program types (both builds).
- 1.0.0-rc.2 — security updates to the native build's image, text and Windows libraries; macOS Open Anyway instructions.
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
