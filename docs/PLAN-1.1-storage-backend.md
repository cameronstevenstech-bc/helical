# Plan for 1.1: the storage backend (the foundation for SFTP and FTPS)

Status: design, written 30 Nov. **Update 4 Dec:** SFTP (1.1.0-alpha.2) was built without this rework: server folders are a path type of their own (`sftp://name/path`), handled the way archive paths are, so local behaviour did not change at all. This document stays as the plan for when more kinds of location make the rework worth its risk. Decisions taken: the SSH library (`golang.org/x/crypto/ssh` and `github.com/pkg/sftp`, accepted by Cameron), passwords in memory only for now (keyring opt-in is a candidate for beta.2), FTPS with `github.com/jlaffaye/ftp`, and Cameron's Raspberry Pi as the first real server.

## Why first

SFTP and FTPS need the program to read and write files that are not on the local disk. Today the shared code calls the operating system directly (`os.Open`, `os.ReadDir` and so on). Before any server can be added, those calls go behind one small interface, with local disk as the first implementation and archives as the second. The rule for this stage: **no new features and no change in behaviour.** The existing tests must pass untouched.

## What is there today (counted 30 Nov)

About 100 direct file-system calls in 15 files. The shared files are byte-identical in both modules, and they must stay that way.

| File | Calls | What it does with files |
|---|---|---|
| `fileops.go` | 23 | copy, paste, new folder / file, rename, unique names |
| `archive.go` | 18 | read zip / tar / tgz as folders |
| `fileops_move.go` | 14 | cut and move, move to zip |
| `playlist.go` | 9 | write the playlist, check files exist |
| `fileops_delete.go` | 8 | delete |
| `main.go` | 7 | listing, preview, API handlers (browser build only) |
| `m3utools.go`, `stats.go`, `flatten.go`, `window.go`, `preview.go`, `hashfile.go`, `scan_*.go` | 1 to 5 each | reading, scanning, hashing, listing |
| `state.go` | 5 | the settings file; stays local always |

The native build has its own listing and preview code that also reads the disk.

## The interface (a sketch, to be argued about)

```go
// A backend is one place files can live: the local disk, an archive, or a server.
type backend interface {
    Stat(p string) (fileInfo, error)
    List(p string) ([]entry, error)                   // one folder, sorted by the caller
    Open(p string) (io.ReadCloser, error)             // streaming read
    Create(p string) (io.WriteCloser, error)          // writes to a temporary name; Close renames it into place
    Mkdir(p string) error
    Rename(from, to string) error
    Remove(p string) error                            // one file or empty folder
    Caps() caps                                       // what this backend can and cannot do
    Close() error
}
```

- `caps` says things like "read only" (archives), "can rename over an existing name" (no for most FTP servers), "server-side copy" (no for SFTP). The interface greys out what a backend cannot do instead of failing.
- Paths: a backend-qualified path, for example `sftp://name/path`, the same idea as the archive paths that already work (`/home/me/a.zip/folder/x.txt`). Local paths do not change.
- Higher operations (copy a folder, Flatten, Delete, Move, playlists) are written once against the interface. They keep today's rules: nothing overwritten, data goes to a temporary name and is renamed when complete, sizes checked afterwards, links never followed.

## Stages (each ends with all tests green, in both modules)

1. **Define the interface and a `localFS`** that does exactly what the code does today. No callers change yet. Tests for `localFS` itself.
2. **Move the read paths** (listing, preview, stats, hashing, Flatten scanning) to the interface. Local and archive behaviour must be unchanged; the existing tests are the proof.
3. **Move the write paths** (copy, paste, new, rename, move, delete, playlist) to the interface, one operation at a time, keeping the safety rules.
4. **Archives as a backend** (read only) instead of special cases scattered in the code.
5. **A fake in-memory backend** used only by tests, to prove the higher operations work against something that is not the disk (including failing halfway, being slow and being cancelled).
6. Only then: SFTP (`1.1.0`), against a loopback SFTP server written in Go for the tests.

## Risks, said plainly

- **Behaviour drift.** The local code has a lot of small, earned rules (link handling, permissions, Windows names, "(copy)" naming). A refactor can lose one without a test noticing. Mitigation: do it in the stages above, add a test for any rule I find that has none, and never mix this stage with new features.
- **Speed.** Interfaces and streaming must not make local listing or Flatten slower. I will time the 1k / 20k / 200k-file trees before and after, as I did for Flatten.
- **Two modules.** The shared files must stay identical, so each stage is made twice and compared.
- **Cannot be tested here:** real servers. Loopback servers I write in Go cover the protocol logic, not real-world quirks.

## Decisions needed from Cameron before stage 6

1. **SSH library for SFTP.** `golang.org/x/crypto/ssh` and `github.com/pkg/sftp` (pure Go, BSD-style licences; I will verify the current versions, licences and known vulnerabilities before you approve). The browser build stops being standard-library-only.
2. **FTPS:** write a small client on `crypto/tls`, or adopt a maintained library.
3. **Passwords:** session-only (the plan's default), or ever saved in the operating system's keyring.
4. **A real server to test against** (for example a Raspberry Pi or a NAS), since the sandbox cannot reach real servers.

Stages 1 to 5 need none of these decisions.
