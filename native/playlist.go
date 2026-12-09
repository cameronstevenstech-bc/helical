package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// playlistExts are the music formats that go into a playlist (the ones MP3 players and phones are likely to read).
var playlistExts = map[string]bool{
	"mp3": true, "m4a": true, "m4b": true, "aac": true, "ogg": true, "oga": true, "opus": true, "flac": true,
	"wav": true, "wma": true, "aif": true, "aiff": true, "mp2": true, "mpc": true, "ape": true, "wv": true,
}

// makePlaylist writes an M3U playlist of the music files among sources into the folder dest and returns it in
// Created, in the order given. A track that sits in the playlist's own folder is written as its bare file name (the
// playlist is meant to be copied to a player together with the music, where both end up in the same folder). A track
// that is somewhere else is written as a path relative to the playlist ("../Album/song.mp3", "Sub/song.mp3"), so the
// playlist plays where it is; only when no relative path exists (another drive on Windows) is the full path written.
// It never overwrites a file, and it does not touch the music. Folders and files that are not music are left out and
// reported.
func makePlaylist(ctx context.Context, dest string, sources []string) (*opResult, error) {
	return makePlaylistNamed(ctx, dest, sources, "", false)
}

// makePlaylistNamed is makePlaylist with a chosen name: stem is the name without ".m3u" ("" picks the folder's name),
// and date adds "_yyyy-MM-dd".
func makePlaylistNamed(ctx context.Context, dest string, sources []string, chosen string, date bool) (*opResult, error) {
	if anyRemote(dest, sources) {
		return nil, errors.New("playlists cannot be made from files on a server yet")
	}
	dir, err := realDir(dest)
	if err != nil {
		return nil, err
	}
	if len(sources) > maxOpSources {
		return nil, errors.New("too many items for one playlist")
	}
	res := &opResult{Created: []string{}}
	type track struct{ entry, title string }
	var tracks []track
	elsewhere, fullPaths := 0, 0
	parents := map[string]bool{}
	seen, names := map[string]bool{}, map[string]bool{}
	repeats, notMusic := 0, 0
	for _, raw := range sources {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		src, err := cleanAbs(raw)
		if err != nil || src == "" || seen[src] {
			continue
		}
		seen[src] = true
		base, isDir, inArch := filepath.Base(src), false, false
		if arch, inner, ok := splitVirtual(src); ok && inner != "" {
			inArch = true
			base = path.Base(inner)
			if ix, ierr := archiveIndex(arch); ierr == nil && ix.dirs[inner] != nil {
				isDir = true
			}
		} else if fi, err := os.Stat(src); err == nil {
			isDir = fi.IsDir()
		}
		if isDir || !playlistExts[extOf(base)] {
			notMusic++
			continue
		}
		if names[strings.ToLower(base)] {
			repeats++
		}
		names[strings.ToLower(base)] = true
		parents[filepath.Dir(src)] = true
		entry := base
		if !inArch { // a file inside an archive is written bare: copying it out extracts it under the same name
			here := filepath.Dir(src)
			if r, e := filepath.EvalSymlinks(here); e == nil {
				here = r
			}
			if here != dir {
				if rel, e := filepath.Rel(dir, filepath.Join(here, base)); e == nil {
					entry = filepath.ToSlash(rel)
				} else {
					entry = filepath.ToSlash(filepath.Join(here, base))
					fullPaths++
				}
				elsewhere++
			}
		}
		tracks = append(tracks, track{entry, base})
	}
	if len(tracks) == 0 {
		return res, errors.New("none of the selected items is a music file")
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\r\n")
	for _, t := range tracks {
		title := strings.TrimSuffix(t.title, filepath.Ext(t.title))
		title = strings.NewReplacer("\r", " ", "\n", " ").Replace(title)
		b.WriteString("#EXTINF:-1," + title + "\r\n" + strings.NewReplacer("\r", "", "\n", "").Replace(t.entry) + "\r\n")
	}
	stem := "Playlist"
	if len(parents) == 1 {
		for p := range parents {
			if bn := filepath.Base(p); bn != "" && bn != "." && bn != string(filepath.Separator) && !strings.HasSuffix(bn, ":") {
				stem = bn
			}
		}
	}
	if t := strings.TrimSpace(chosen); t != "" {
		stem = t
	}
	want := buildName(stem, "m3u", date, time.Now())
	if err := validName(want); err != nil {
		return res, err
	}
	name, renamed := uniqueName(dir, want, false)
	final := filepath.Join(dir, name)
	part := final + ".part"
	if err := os.WriteFile(part, []byte(b.String()), 0o644); err != nil {
		return res, err
	}
	if err := os.Rename(part, final); err != nil {
		os.Remove(part)
		return res, err
	}
	res.Created = append(res.Created, final)
	res.Items = len(tracks)
	if renamed {
		res.Renamed++
	}
	if notMusic > 0 {
		res.skip("%d selected item%s not music, left out", notMusic, map[bool]string{true: " was", false: "s were"}[notMusic == 1])
	}
	if elsewhere > 0 {
		msg := "%d track%s in other folders, so the playlist uses paths relative to where it is saved and plays here as it is. If you copy it with its music into one folder (to a player, say), run Check playlist, then Fix, on the copy"
		if fullPaths > 0 {
			msg += " (%d on another drive, so written as full paths)"
			res.skip(msg, elsewhere, map[bool]string{true: " is", false: "s are"}[elsewhere == 1], fullPaths)
		} else {
			res.skip(msg, elsewhere, map[bool]string{true: " is", false: "s are"}[elsewhere == 1])
		}
	}
	if repeats > 0 {
		res.skip("%d track name%s repeat%s: if copied together into one folder, a player would see \"(copy)\" names that this playlist does not list", repeats, map[bool]string{true: "", false: "s"}[repeats == 1], map[bool]string{true: "s", false: ""}[repeats == 1])
	}
	return res, nil
}

// ---- reading a playlist (File Details shows its tracks) ----

type m3uTrack struct {
	Title   string `json:"title"`
	File    string `json:"file"`              // as written in the playlist
	Missing bool   `json:"missing,omitempty"` // a local file that is not where the playlist says
	Path    string `json:"path,omitempty"`    // where the file is on this computer (empty for web addresses and missing files)
	Size    int64  `json:"size,omitempty"`    // of that file
	Mod     int64  `json:"mod,omitempty"`     // Unix ms
}

// asEntry is the track as a listing entry, for putting it on the Select list.
func (t m3uTrack) asEntry() entry {
	b := bareName(t.Path)
	_, ext := splitExt(b)
	return entry{Name: b, Path: t.Path, Size: t.Size, Mod: t.Mod, Ext: strings.ToLower(ext)}
}

type m3uInfo struct {
	Tracks    []m3uTrack `json:"tracks"`
	Missing   int        `json:"missing"`
	Truncated bool       `json:"truncated,omitempty"`
}

const (
	m3uMaxBytes  = 4 << 20
	m3uMaxTracks = 5000
)

func isM3UExt(ext string) bool { return ext == "m3u" || ext == "m3u8" }

// parseM3U reads an M3U / M3U8 playlist: UTF-8, or Latin-1 when it is not valid UTF-8. A track is the title from its
// #EXTINF line (or the file name) and the file as written. Relative entries are looked up next to the playlist (with
// "\" read as "/" when needed) and flagged as missing when they are not there; web addresses are not checked.
func parseM3U(p string) (*m3uInfo, error) {
	rp, err := realFile(p)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(rp)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, m3uMaxBytes))
	if err != nil {
		return nil, err
	}
	text := string(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if !utf8.ValidString(text) {
		r := make([]rune, len(raw))
		for i, b := range raw {
			r[i] = rune(b)
		}
		text = string(r)
	}
	_, _, inArch := splitVirtual(p)
	base := filepath.Dir(rp)
	info := &m3uInfo{Tracks: []m3uTrack{}}
	title := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#EXTINF:"):
			if i := strings.Index(line, ","); i >= 0 {
				title = strings.TrimSpace(line[i+1:])
			}
		case strings.HasPrefix(line, "#"):
		default:
			if len(info.Tracks) >= m3uMaxTracks {
				info.Truncated = true
				break
			}
			t := m3uTrack{Title: title, File: line}
			title = ""
			if t.Title == "" {
				b := line
				if i := strings.LastIndexAny(b, `/\`); i >= 0 {
					b = b[i+1:]
				}
				t.Title = strings.TrimSuffix(b, filepath.Ext(b))
			}
			if !strings.Contains(line, "://") && !inArch {
				q := strings.TrimPrefix(line, "file://")
				if !filepath.IsAbs(q) && !strings.HasPrefix(q, "/") {
					q = filepath.Join(base, q)
				}
				if fi, err := os.Stat(q); err == nil {
					t.Path, t.Size, t.Mod = q, fi.Size(), fi.ModTime().UnixMilli()
				} else if q2 := filepath.FromSlash(strings.ReplaceAll(q, `\`, "/")); statOK(q2) {
					fi, _ := os.Stat(q2)
					t.Path, t.Size, t.Mod = q2, fi.Size(), fi.ModTime().UnixMilli()
				} else {
					t.Missing = true
					info.Missing++
				}
			}
			info.Tracks = append(info.Tracks, t)
		}
	}
	return info, nil
}

func statOK(p string) bool { _, err := os.Stat(p); return err == nil }
