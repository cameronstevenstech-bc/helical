package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

var blockedExts = map[string]bool{}

func init() {
	for _, e := range strings.Fields("exe com bat cmd ps1 psm1 vbs vbe js jse wsf wsh msi msp scr lnk hta cpl jar reg pif url appref-ms sh app command desktop " +
		// scripts that the system may run when opened (a .py on Windows with Python installed, for one), and Linux
		// programs and installers
		"bash zsh ksh csh tcsh fish py pyw pyc pyo pyz pyzw rb rbw pl pm php phar lua tcl mjs cjs ahk applescript scpt jl ps1xml psc1 msc gadget application xbap jnlp inf run bin appimage") {
		blockedExts[e] = true
	}
}

type entry struct {
	Name, Path string
	Dir        bool
	Size, Mod  int64 // Mod is Unix ms
	Ext        string
	Hidden     bool
	Link       bool
	Arc        bool   // an archive file that can be browsed like a folder
	Rel        string // flattened view only: the folder it lives in, relative to the flattened folder
}

type crumb struct{ Name, Path string }

type listResp struct {
	Path, Parent string
	HasParent    bool
	Crumbs       []crumb
	Entries      []entry
	Truncated    bool
	Skipped      int
	Flat         bool // every file below the folder, as one list
}

var errBlocked = errors.New("this file type can run code, so it is not opened from here")

func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// listDir lists a folder. An empty path means "This PC" (drive list) on Windows and "/" elsewhere.
func listDir(p string, showHidden bool, max int) (*listResp, error) {
	return listDirOpt(context.Background(), p, showHidden, max, false)
}

// listDirOpt lists a folder, or with flat every file below it as one list.
func listDirOpt(ctx context.Context, p string, showHidden bool, max int, flat bool) (*listResp, error) {
	if isRemote(p) {
		return remoteListResp(p, showHidden, max, flat)
	}
	if p == "" && runtime.GOOS != "windows" {
		p = "/"
	}
	if p != "" {
		p = filepath.Clean(p)
	}
	resp := &listResp{Path: p, Crumbs: crumbsFor(p), Entries: []entry{}}
	if p != "" && flat {
		if _, _, ok := splitVirtual(p); ok {
			return nil, errors.New("a folder inside an archive cannot be flattened")
		}
		es, sk, tr, err := flatList(ctx, p, showHidden, max)
		if err != nil {
			return nil, err
		}
		if parent := filepath.Dir(p); parent != p {
			resp.Parent, resp.HasParent = parent, true
		} else if runtime.GOOS == "windows" {
			resp.HasParent = true
		}
		resp.Entries, resp.Skipped, resp.Truncated, resp.Flat = es, sk, tr, true
		return resp, nil
	}
	if p == "" {
		for _, d := range listDrives() {
			resp.Entries = append(resp.Entries, entry{Name: strings.TrimSuffix(d, `\`), Path: d, Dir: true})
		}
		return resp, nil
	}
	if parent := filepath.Dir(p); parent != p {
		resp.Parent, resp.HasParent = parent, true
	} else if runtime.GOOS == "windows" {
		resp.HasParent = true // drive root -> "This PC"
	}
	if arch, inner, ok := splitVirtual(p); ok {
		es, skipped, trunc, err := archiveList(arch, inner, showHidden)
		if err != nil {
			return nil, err
		}
		sortEntries(es)
		resp.Entries, resp.Skipped, resp.Truncated = es, skipped, trunc
		if len(resp.Entries) > max {
			resp.Entries, resp.Truncated = resp.Entries[:max], true
		}
		return resp, nil
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, errors.New("not a folder")
	}
	des, err := os.ReadDir(p)
	if err != nil && len(des) == 0 {
		return nil, err
	}
	if err != nil {
		resp.Skipped++
	}
	for _, de := range des {
		li, err := de.Info()
		if err != nil {
			resp.Skipped++
			continue
		}
		name := de.Name()
		e := entry{Name: name, Path: filepath.Join(p, name), Hidden: isHidden(name, li)}
		if !showHidden && e.Hidden {
			continue
		}
		info := li
		if li.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			e.Link = true
			if t, err := os.Stat(e.Path); err == nil {
				info = t
			}
		}
		e.Dir = info.IsDir()
		if !e.Dir {
			e.Size = info.Size()
			e.Ext = extOf(name)
			e.Arc = isArchiveName(name)
		}
		e.Mod = info.ModTime().UnixMilli()
		resp.Entries = append(resp.Entries, e)
	}
	sort.SliceStable(resp.Entries, func(i, j int) bool {
		a, b := resp.Entries[i], resp.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	if len(resp.Entries) > max {
		resp.Entries = resp.Entries[:max]
		resp.Truncated = true
	}
	return resp, nil
}

func crumbsFor(dir string) []crumb {
	var out []crumb
	if runtime.GOOS == "windows" {
		out = append(out, crumb{Name: "This PC", Path: ""})
		if dir == "" {
			return out
		}
	}
	vol := filepath.VolumeName(dir)
	sep := string(filepath.Separator)
	cur := vol + sep
	rootName := vol
	if vol == "" {
		rootName = sep
	}
	out = append(out, crumb{Name: rootName, Path: cur})
	for _, part := range strings.Split(dir[len(vol):], sep) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		out = append(out, crumb{Name: part, Path: cur})
	}
	return out
}

// openPath opens (or reveals) a file. Risky extensions return errBlocked unless allowExec is set.
func openPath(p string, reveal, allowExec bool) error {
	if isRemote(p) { // a file on a server: Open uses a temporary downloaded copy
		if reveal {
			return errors.New("Show in folder works for files on this computer only")
		}
		if !allowExec && blockedExts[extOf(remoteName(p))] {
			return errBlocked
		}
		rp, err := realFile(p)
		if err != nil {
			return err
		}
		return shellOpen(rp)
	}
	if !filepath.IsAbs(p) {
		return errors.New("an absolute path is required")
	}
	shown := p
	if arch, inner, ok := splitVirtual(p); ok && inner != "" {
		if reveal {
			p = arch // a file inside an archive: Show in folder reveals the archive
		}
	} else if _, err := os.Stat(p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errors.New("file not found")
		}
		return err
	}
	if reveal {
		return revealPath(p)
	}
	if !allowExec && blockedExts[extOf(filepath.Base(shown))] {
		return errBlocked
	}
	rp, err := realFile(p) // inside an archive this extracts a temporary copy
	if err != nil {
		return err
	}
	return shellOpen(rp)
}

// remoteListResp is listDirOpt for a folder on a server.
func remoteListResp(p string, showHidden bool, max int, flat bool) (*listResp, error) {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return nil, errors.New("not a valid server path")
	}
	if flat {
		return nil, errors.New("Flatten" + notOnServer)
	}
	p = remoteJoin(conn, rp)
	es, skipped, trunc, err := remoteList(p, showHidden, max)
	if err != nil {
		return nil, err
	}
	resp := &listResp{Path: p, Crumbs: remoteCrumbs(p), Entries: es, Skipped: skipped, Truncated: trunc}
	if parent := remoteParent(p); parent != "" {
		resp.Parent, resp.HasParent = parent, true
	}
	return resp, nil
}
