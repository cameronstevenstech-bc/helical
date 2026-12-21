package main

// File operations: New Folder and Copy/Paste. Both builds share this file.
//
// Rules that keep it safe:
//   - nothing is ever overwritten: a name that is taken gets "(copy)", "(copy 2)", ...
//   - an original is removed only by Cut/Paste and Move to Zip, and only after it was renamed into place or fully
//     copied (or zipped and the zip read back and verified); anything that could not be copied keeps its original
//   - symbolic links are copied as links, never followed, so a link cannot pull in (or loop through) other trees
//   - a folder cannot be pasted into itself
//   - files inside archives can be copied out (extracted); nothing is ever written into an archive
//   - only regular files, folders and symbolic links are copied; devices, sockets and pipes are skipped

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxOpEntries = 200000 // files and folders in one paste
	maxOpSources = 5000
	maxSkipNotes = 12
)

// opResult describes what a paste did.
type opResult struct {
	Created []string `json:"created"`           // top-level items made in the destination
	Items   int      `json:"items"`             // files, folders and links copied
	Bytes   int64    `json:"bytes"`             // file bytes copied
	Renamed int      `json:"renamed"`           // top-level items that got a "(copy)" name
	Skipped []string `json:"skipped,omitempty"` // things that were not copied, with the reason
	More    int      `json:"more,omitempty"`    // skipped notes beyond the first few
	Moved   int      `json:"moved,omitempty"`   // top-level items whose originals were removed (Cut/Move, Move to Zip)
	Removed []string `json:"removed,omitempty"` // the original paths of those items
}

func (r *opResult) skip(format string, a ...any) {
	if len(r.Skipped) >= maxSkipNotes {
		r.More++
		return
	}
	r.Skipped = append(r.Skipped, fmt.Sprintf(format, a...))
}

// validName rejects names that are empty, escape the folder or that no common file system allows.
func validName(n string) error {
	t := strings.TrimSpace(n)
	switch {
	case t == "":
		return errors.New("type a name for the folder")
	case t == "." || t == "..":
		return errors.New("that name is not allowed")
	case len(n) > 255:
		return errors.New("that name is too long")
	case strings.ContainsAny(n, "/\x00") || (runtime.GOOS == "windows" && strings.ContainsAny(n, `\:*?"<>|`)):
		return errors.New("a name cannot contain / \\ : * ? \" < > |")
	case runtime.GOOS == "windows" && (strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ")):
		return errors.New("a name cannot end with a dot or a space")
	}
	return nil
}

// realDir checks that p is an ordinary folder on disk (not inside an archive) and returns it cleaned.
func realDir(p string) (string, error) {
	if isRemote(p) {
		return "", errNotOnServer
	}
	p, err := cleanAbs(p)
	if err != nil || p == "" {
		return "", errors.New("choose a folder first")
	}
	if _, inner, ok := splitVirtual(p); ok && inner != "" {
		return "", errors.New("files cannot be added to an archive")
	}
	fi, err := os.Stat(p)
	if err != nil {
		return "", errors.New("that folder could not be opened")
	}
	if !fi.IsDir() {
		return "", errors.New("that is not a folder")
	}
	return p, nil
}

// makeDir creates one new folder (never replaces anything) and returns its path.
func makeDir(parent, name string) (string, error) {
	if err := validName(name); err != nil {
		return "", err
	}
	if isRemote(parent) {
		return remoteMakeDir(parent, name)
	}
	dir, err := realDir(parent)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	full := filepath.Join(dir, name)
	if err := os.Mkdir(full, 0o777); err != nil { // the umask trims this to the usual 0755
		switch {
		case errors.Is(err, fs.ErrExist):
			return "", errors.New("“" + name + "” already exists here")
		case errors.Is(err, fs.ErrPermission):
			return "", errors.New("you do not have permission to add a folder here")
		}
		return "", err
	}
	return full, nil
}

// uniqueName returns name, or "name (copy)" / "name (copy 2)" ... when the name is taken. Files keep their extension.
func uniqueName(dir, name string, isDir bool) (string, bool) {
	taken := func(n string) bool { _, err := os.Lstat(filepath.Join(dir, n)); return err == nil }
	if !taken(name) {
		return name, false
	}
	stem, ext := name, ""
	if !isDir {
		if e := filepath.Ext(name); e != "" && e != name {
			stem, ext = strings.TrimSuffix(name, e), e
		}
	}
	for i := 1; i < 10000; i++ {
		suffix := " (copy)"
		if i > 1 {
			suffix = " (copy " + strconv.Itoa(i) + ")"
		}
		if n := stem + suffix + ext; !taken(n) {
			return n, true
		}
	}
	return name + " (copy)", true
}

type copier struct {
	ctx context.Context
	res *opResult
	n   int
	buf []byte
}

// copyInto copies every source into the folder dest. It stops early when ctx is cancelled.
func copyInto(ctx context.Context, dest string, sources []string) (*opResult, error) {
	if isRemote(dest) {
		return copyIntoRemote(ctx, dest, sources)
	}
	dir, err := realDir(dest)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, errors.New("nothing to paste")
	}
	if len(sources) > maxOpSources {
		return nil, errors.New("too many items to paste at once")
	}
	dirReal, _ := filepath.EvalSymlinks(dir)
	if dirReal == "" {
		dirReal = dir
	}
	c := &copier{ctx: ctx, res: &opResult{Created: []string{}}, buf: make([]byte, 1<<20)}
	seen := map[string]bool{}
	for _, raw := range sources {
		if ctx.Err() != nil {
			return c.res, ctx.Err()
		}
		if isRemote(raw) { // from a server to this computer
			if seen[raw] {
				continue
			}
			seen[raw] = true
			if err := c.copyTopRemoteSource(dir, raw); err != nil {
				if ctx.Err() != nil {
					return c.res, ctx.Err()
				}
				c.res.skip("%s: %s", remoteName(raw), friendly(err))
			}
			continue
		}
		src, err := cleanAbs(raw)
		if err != nil || src == "" || seen[src] {
			continue
		}
		seen[src] = true
		if err := c.copyTop(dir, dirReal, src); err != nil {
			if ctx.Err() != nil {
				return c.res, ctx.Err()
			}
			c.res.skip("%s: %s", filepath.Base(src), friendly(err))
		}
	}
	return c.res, nil
}

func friendly(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "no longer exists"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, syscall.EFBIG):
		return "too big for this drive (FAT32 drives, such as most USB sticks, hold files of up to 4 GB)"
	case errors.Is(err, syscall.ENOSPC):
		return "the drive is full"
	case errors.Is(err, syscall.EROFS):
		return "the drive is read-only"
	case errors.Is(err, syscall.EINVAL):
		return "this drive does not accept that name (FAT and exFAT drives, such as most USB sticks, refuse : ? * \" < > | and \\ in names)"
	}
	return err.Error()
}

func (c *copier) copyTop(dir, dirReal, src string) error {
	// a file inside an archive is extracted to a temporary file, then copied out like any other file
	if arch, inner, ok := splitVirtual(src); ok && inner != "" {
		if ix, ierr := archiveIndex(arch); ierr == nil && ix.dirs[inner] != nil {
			// a folder inside an archive: the folder and everything in it is extracted
			name, renamed := uniqueName(dir, path.Base(inner), true)
			if err := c.copyInnerTree(arch, inner, filepath.Join(dir, name)); err != nil {
				return err
			}
			c.done(filepath.Join(dir, name), renamed)
			return nil
		}
		rp, err := realFile(src)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return errors.New("no longer in the archive")
			}
			return err
		}
		name, renamed := uniqueName(dir, path.Base(inner), false)
		fi, err := os.Stat(rp)
		if err != nil {
			return err
		}
		if err := c.copyFile(rp, filepath.Join(dir, name), fi); err != nil {
			return err
		}
		c.done(filepath.Join(dir, name), renamed)
		return nil
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		// refuse to copy a folder into itself or one of its own subfolders
		if sr, err := filepath.EvalSymlinks(src); err == nil {
			if dirReal == sr || strings.HasPrefix(dirReal, sr+string(filepath.Separator)) {
				return errors.New("a folder cannot be pasted into itself")
			}
		}
	}
	name, renamed := uniqueName(dir, filepath.Base(src), fi.IsDir())
	dst := filepath.Join(dir, name)
	if err := c.copyNode(src, dst, fi); err != nil {
		return err
	}
	c.done(dst, renamed)
	return nil
}

func (c *copier) done(dst string, renamed bool) {
	c.res.Created = append(c.res.Created, dst)
	if renamed {
		c.res.Renamed++
	}
}

func (c *copier) copyNode(src, dst string, fi fs.FileInfo) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if c.n++; c.n > maxOpEntries {
		return errors.New("too many files in one paste; copy in smaller parts")
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return fmt.Errorf("link not copied (%s)", friendly(err))
		}
		c.res.Items++
		return nil
	case fi.IsDir():
		if err := os.Mkdir(dst, fi.Mode().Perm()|0o700); err != nil {
			return err
		}
		c.res.Items++
		ents, err := os.ReadDir(src)
		if err != nil {
			c.res.skip("%s: %s", filepath.Base(src), friendly(err))
			return nil // keep the empty folder that was made
		}
		for _, e := range ents {
			cfi, err := e.Info()
			if err != nil {
				c.res.skip("%s: %s", e.Name(), friendly(err))
				continue
			}
			if err := c.copyNode(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), cfi); err != nil {
				if c.ctx.Err() != nil || c.n > maxOpEntries {
					return err
				}
				c.res.skip("%s: %s", e.Name(), friendly(err))
			}
		}
		_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
		return nil
	case fi.Mode().IsRegular():
		return c.copyFile(src, dst, fi)
	}
	c.res.skip("%s: not a regular file (device, socket or pipe), skipped", filepath.Base(src))
	return nil
}

func (c *copier) copyFile(src, dst string, fi fs.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	var n int64
	for {
		if err = c.ctx.Err(); err != nil {
			break
		}
		var k int
		k, err = in.Read(c.buf)
		if k > 0 {
			if _, werr := out.Write(c.buf[:k]); werr != nil {
				err = werr
				break
			}
			n += int64(k)
		}
		if err == io.EOF {
			err = nil
			break
		}
		if err != nil {
			break
		}
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst) // never leave a half-written file behind
		return err
	}
	_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	c.res.Items++
	c.res.Bytes += n
	return nil
}

// copyInnerTree extracts the folder inner of archive arch, with everything below it, into the new folder dst. A member
// that cannot be extracted (encrypted, over the size limit) is skipped and reported; the rest is still copied.
func (c *copier) copyInnerTree(arch, inner, dst string) error {
	ix, err := archiveIndex(arch)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	kids := ix.dirs[inner]
	names := make([]string, 0, len(kids))
	for n := range kids {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		k, full := kids[n], path.Join(inner, n)
		if k.dir {
			if err := c.copyInnerTree(arch, full, filepath.Join(dst, n)); err != nil {
				if c.ctx.Err() != nil {
					return c.ctx.Err()
				}
				c.res.skip("%s: %s", n, friendly(err))
			}
			continue
		}
		rp, err := extractInner(arch, full)
		if err != nil {
			c.res.skip("%s: %s", n, friendly(err))
			continue
		}
		fi, err := os.Stat(rp)
		if err == nil {
			err = c.copyFile(rp, filepath.Join(dst, n), fi)
		}
		if err != nil {
			if c.ctx.Err() != nil {
				return c.ctx.Err()
			}
			c.res.skip("%s: %s", n, friendly(err))
		}
	}
	return nil
}

// ---------- names: the date option, New File and Rename ----------

// dateStamp is the date added to names, always yyyy-MM-dd.
func dateStamp(t time.Time) string { return t.Format("2006-01-02") }

// splitExt splits a file name into its stem and extension (without the dot). A leading dot is part of the stem
// (".bashrc" has no extension), and a name with no usable extension returns "".
func splitExt(name string) (stem, ext string) {
	e := filepath.Ext(name)
	if e == "" || e == name || e == "." {
		return name, ""
	}
	return strings.TrimSuffix(name, e), e[1:]
}

// buildName joins a stem and an extension, adding "_yyyy-MM-dd" after the stem when date is set.
func buildName(stem, ext string, date bool, t time.Time) string {
	stem = strings.TrimSpace(stem)
	if date {
		stem += "_" + dateStamp(t)
	}
	if ext != "" {
		return stem + "." + ext
	}
	return stem
}

// cleanExt accepts an extension typed with or without its dot and rejects anything that is not one.
func cleanExt(ext string) (string, error) {
	e := strings.TrimPrefix(strings.TrimSpace(ext), ".")
	if len(e) > 16 {
		return "", errors.New("that extension is too long")
	}
	for _, r := range e {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '+') {
			return "", errors.New("an extension can use letters, digits, - _ and + only")
		}
	}
	return e, nil
}

// makeFile creates one new empty file (never replaces anything) and returns its path.
func makeFile(parent, stem, ext string, date bool) (string, error) {
	ext, err := cleanExt(ext)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(stem) == "" {
		return "", errors.New("type a name for the file")
	}
	name := buildName(stem, ext, date, time.Now())
	if err := validName(name); err != nil {
		return "", err
	}
	if isRemote(parent) {
		return remoteMakeFile(parent, name)
	}
	dir, err := realDir(parent)
	if err != nil {
		return "", err
	}
	full := filepath.Join(dir, name)
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666) // O_EXCL: fails rather than replace
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrExist):
			return "", errors.New("“" + name + "” already exists here")
		case errors.Is(err, fs.ErrPermission):
			return "", errors.New("you do not have permission to add a file here")
		}
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return full, nil
}

// renameItem renames one file or folder in place (it never moves it to another folder and never replaces anything).
// With date set, "_yyyy-MM-dd" is added to the new name, before the extension for a file.
func renameItem(p, newName string, date bool) (string, error) {
	if isRemote(p) {
		return remoteRename(p, newName, date)
	}
	p, err := cleanAbs(p)
	if err != nil || p == "" {
		return "", errors.New("choose an item first")
	}
	if _, inner, ok := splitVirtual(p); ok && inner != "" {
		return "", errors.New("items inside an archive cannot be renamed")
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return "", errors.New("that item could not be found")
	}
	stem, ext := newName, ""
	if !fi.IsDir() {
		stem, ext = splitExt(strings.TrimSpace(newName))
	}
	name := buildName(stem, ext, date, time.Now())
	if err := validName(name); err != nil {
		return "", err
	}
	dest := filepath.Join(filepath.Dir(p), name)
	if dest == p {
		return p, nil // the same name: nothing to do
	}
	if ofi, lerr := os.Lstat(dest); lerr == nil && !os.SameFile(fi, ofi) { // SameFile allows a change of letter case only
		return "", errors.New("“" + name + "” already exists here")
	}
	if err := os.Rename(p, dest); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return "", errors.New("you do not have permission to rename this")
		}
		return "", err
	}
	return dest, nil
}
