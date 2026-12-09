package main

// Browsing inside archives (zip, tar, tar.gz/tgz, tar.bz2/tbz2, and single-file gz/bz2) as if they were folders.
// Standard library only. Nothing is ever extracted to a location taken from an archive's own file names:
// a file is extracted only when it is previewed or opened, to a hash-named file in a private temp folder.

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"crypto/sha1"
	hexenc "encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	aMaxEntries  = 100_000   // entries listed from one archive
	aMaxScan     = 2 << 30   // bytes read while scanning a compressed tar
	aMaxExtract  = 512 << 20 // largest single file extracted for preview/open
	aCacheLimit  = 1 << 30   // total size of the extraction cache
	aCacheTarget = 768 << 20 // evict down to this
	aScanTimeout = 20 * time.Second
)

var errEncrypted = errors.New("this file is password protected")

type archKind int

const (
	kindNone archKind = iota
	kindZip
	kindTar
	kindTarGz
	kindTarBz2
	kindGz
	kindBz2
)

func archiveKind(name string) archKind {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".zip"):
		return kindZip
	case strings.HasSuffix(n, ".tar.gz"), strings.HasSuffix(n, ".tgz"):
		return kindTarGz
	case strings.HasSuffix(n, ".tar.bz2"), strings.HasSuffix(n, ".tbz2"), strings.HasSuffix(n, ".tbz"):
		return kindTarBz2
	case strings.HasSuffix(n, ".tar"):
		return kindTar
	case strings.HasSuffix(n, ".gz"):
		return kindGz
	case strings.HasSuffix(n, ".bz2"):
		return kindBz2
	}
	return kindNone
}

func isArchiveName(name string) bool { return archiveKind(name) != kindNone }

// splitVirtual recognises a path that goes into an archive: the outermost path component that is a regular
// archive file is the archive, and the rest is the path inside it ("" for the archive itself).
func splitVirtual(p string) (arch, inner string, ok bool) {
	if p == "" || !filepath.IsAbs(p) {
		return "", "", false
	}
	vol := filepath.VolumeName(p)
	sep := byte(filepath.Separator)
	for i := len(vol) + 1; i <= len(p); i++ {
		if i < len(p) && p[i] != sep {
			continue
		}
		prefix := p[:i]
		if !isArchiveName(filepath.Base(prefix)) {
			continue
		}
		if fi, err := os.Stat(prefix); err == nil && fi.Mode().IsRegular() {
			in := ""
			if i < len(p) {
				in = strings.Trim(filepath.ToSlash(p[i+1:]), "/")
			}
			return prefix, in, true
		}
	}
	return "", "", false
}

// ---- index ----

type aChild struct {
	name string
	dir  bool
	size int64
	mod  int64
	enc  bool
}

type aIndex struct {
	dirs    map[string]map[string]*aChild // inner dir ("" = root) -> children by name
	trunc   bool
	skipped int
}

func newAIndex() *aIndex { return &aIndex{dirs: map[string]map[string]*aChild{"": {}}} }

// add records one archive member. name is the raw member name.
func (ix *aIndex) add(name string, dir bool, size, mod int64, enc, backslash bool, count *int) {
	if backslash {
		name = strings.ReplaceAll(name, "\\", "/")
	}
	if name == "" || strings.ContainsRune(name, 0) {
		ix.skipped++
		return
	}
	parts := strings.Split(strings.Trim(name, "/"), "/")
	clean := parts[:0]
	for _, s := range parts {
		switch s {
		case "", ".":
		case "..":
			ix.skipped++ // would climb out of the archive: not listed
			return
		default:
			clean = append(clean, s)
		}
	}
	if len(clean) == 0 {
		return
	}
	if *count >= aMaxEntries {
		ix.trunc = true
		return
	}
	*count++
	parent := ""
	for i, s := range clean {
		last := i == len(clean)-1
		kids := ix.dirs[parent]
		c := kids[s]
		if c == nil {
			c = &aChild{name: s, dir: !last || dir}
			kids[s] = c
		}
		if last {
			c.dir = c.dir || dir
			if !dir {
				c.dir, c.size, c.enc = false, size, enc
			}
			if mod > 0 {
				c.mod = mod
			}
		}
		full := path.Join(parent, s)
		if c.dir {
			if ix.dirs[full] == nil {
				ix.dirs[full] = map[string]*aChild{}
			}
		}
		parent = full
	}
}

type aCacheEnt struct {
	ix        *aIndex
	mod, size int64
	used      time.Time
}

var (
	aMu    sync.Mutex
	aCache = map[string]*aCacheEnt{}
)

// archiveIndex returns the (cached) member tree of an archive.
func archiveIndex(arch string) (*aIndex, error) {
	fi, err := os.Stat(arch)
	if err != nil {
		return nil, err
	}
	key := arch
	aMu.Lock()
	if c := aCache[key]; c != nil && c.mod == fi.ModTime().UnixNano() && c.size == fi.Size() {
		c.used = time.Now()
		aMu.Unlock()
		return c.ix, nil
	}
	aMu.Unlock()
	ix, err := buildIndex(arch, fi)
	if err != nil {
		return nil, err
	}
	aMu.Lock()
	aCache[key] = &aCacheEnt{ix: ix, mod: fi.ModTime().UnixNano(), size: fi.Size(), used: time.Now()}
	for len(aCache) > 8 { // forget the least recently used
		var oldK string
		var oldT time.Time
		for k, c := range aCache {
			if oldK == "" || c.used.Before(oldT) {
				oldK, oldT = k, c.used
			}
		}
		delete(aCache, oldK)
	}
	aMu.Unlock()
	return ix, nil
}

// countingReader stops a scan that reads too much or runs too long (a decompression bomb).
type countingReader struct {
	r        io.Reader
	n        int64
	deadline time.Time
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > aMaxScan {
		return n, errors.New("archive is too large to scan")
	}
	if !c.deadline.IsZero() && time.Now().After(c.deadline) {
		return n, errors.New("scanning the archive took too long")
	}
	return n, err
}

func buildIndex(arch string, fi os.FileInfo) (ix *aIndex, err error) {
	defer func() {
		if r := recover(); r != nil {
			ix, err = nil, errors.New("this archive could not be read")
		}
	}()
	ix = newAIndex()
	count := 0
	base := filepath.Base(arch)
	switch k := archiveKind(base); k {
	case kindZip:
		zr, e := zip.OpenReader(arch)
		if e != nil {
			return nil, errors.New("this is not a readable zip file")
		}
		defer zr.Close()
		for _, f := range zr.File {
			ix.add(f.Name, f.FileInfo().IsDir(), int64(f.UncompressedSize64), f.Modified.UnixMilli(), f.Flags&1 != 0, true, &count)
		}
	case kindGz, kindBz2:
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if name == "" {
			name = "content"
		}
		ix.add(name, false, 0, fi.ModTime().UnixMilli(), false, false, &count)
	default: // tar variants
		f, e := os.Open(arch)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		src, e := tarSource(f, k)
		if e != nil {
			return nil, errors.New("this archive could not be read")
		}
		cr := &countingReader{r: src, deadline: time.Now().Add(aScanTimeout)}
		if k == kindTar {
			cr.deadline = time.Time{}
		}
		tr := tar.NewReader(cr)
		for {
			h, e := tr.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				if count == 0 {
					return nil, errors.New("this archive could not be read")
				}
				ix.trunc = true // damaged or too long: show what was read
				break
			}
			switch h.Typeflag {
			case tar.TypeDir:
				ix.add(h.Name, true, 0, h.ModTime.UnixMilli(), false, false, &count)
			case tar.TypeReg:
				ix.add(h.Name, false, h.Size, h.ModTime.UnixMilli(), false, false, &count)
			default:
				ix.skipped++
			}
		}
	}
	return ix, nil
}

func tarSource(f *os.File, k archKind) (io.Reader, error) {
	switch k {
	case kindTarGz:
		return gzip.NewReader(f)
	case kindTarBz2:
		return bzip2.NewReader(f), nil
	}
	return f, nil
}

// archiveList lists one folder inside an archive as entries whose paths continue the real path.
func archiveList(arch, inner string, showHidden bool) (es []entry, skipped int, trunc bool, err error) {
	ix, err := archiveIndex(arch)
	if err != nil {
		return nil, 0, false, err
	}
	kids, ok := ix.dirs[inner]
	if !ok {
		return nil, 0, false, os.ErrNotExist
	}
	for name, c := range kids {
		hidden := strings.HasPrefix(name, ".")
		if hidden && !showHidden {
			continue
		}
		e := entry{Name: name, Path: filepath.Join(arch, filepath.FromSlash(inner), name), Dir: c.dir, Mod: c.mod, Hidden: hidden}
		if !c.dir {
			e.Size, e.Ext = c.size, extOf(name)
		}
		es = append(es, e)
	}
	return es, ix.skipped, ix.trunc, nil
}

// sortEntries orders folders first, then names case-insensitively.
func sortEntries(es []entry) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
}

// scanArchive is the statistics scan of one folder inside an archive.
func scanArchive(arch, inner string) (*dirNode, error) {
	n := &dirNode{}
	ix, err := archiveIndex(arch)
	if err != nil {
		return n, err
	}
	kids, ok := ix.dirs[inner]
	if !ok {
		return n, os.ErrNotExist
	}
	for name, c := range kids {
		if c.dir {
			n.subdirs = append(n.subdirs, filepath.Join(arch, filepath.FromSlash(inner), name))
		} else {
			n.files = append(n.files, fileRec{size: c.size, mod: c.mod})
		}
	}
	return n, nil
}

// ---- extraction cache ----

var (
	aDirOnce sync.Once
	aDir     string
	exMu     sync.Mutex
)

func cacheDir() string {
	aDirOnce.Do(func() {
		sweepOldCaches()
		d, err := os.MkdirTemp("", "helical-arc-")
		if err == nil {
			aDir = d
		}
	})
	return aDir
}

// sweepOldCaches removes cache folders left by runs that were killed.
func sweepOldCaches() {
	des, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	for _, de := range des {
		if de.IsDir() && strings.HasPrefix(de.Name(), "helical-arc-") {
			if fi, err := de.Info(); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				os.RemoveAll(filepath.Join(os.TempDir(), de.Name()))
			}
		}
	}
}

// cleanupArchiveCache deletes this run's extracted files.
func cleanupArchiveCache() {
	remoteDisconnectAll()
	if aDir != "" {
		os.RemoveAll(aDir)
	}
}

// realFile returns a path on disk for p: p itself, or for a file inside an archive a temporary extracted copy.
func realFile(p string) (string, error) {
	if isRemote(p) { // a file on a server: a temporary downloaded copy
		return remoteFetch(p)
	}
	arch, inner, ok := splitVirtual(p)
	if !ok || inner == "" {
		if ok {
			return arch, nil
		}
		return p, nil
	}
	return extractInner(arch, inner)
}

// innerBase is the file name of a member (used for its extension).
func innerBase(inner string) string { return path.Base(inner) }

func extractInner(arch, inner string) (string, error) {
	ix, err := archiveIndex(arch)
	if err != nil {
		return "", err
	}
	dirp, name := path.Split(inner)
	c := ix.dirs[strings.Trim(dirp, "/")][name]
	if c == nil || c.dir {
		return "", os.ErrNotExist
	}
	if c.enc {
		return "", errEncrypted
	}
	if c.size > aMaxExtract {
		return "", fmt.Errorf("this file is larger than the %d MB extraction limit", aMaxExtract>>20)
	}
	dir := cacheDir()
	if dir == "" {
		return "", errors.New("no temporary folder is available")
	}
	fi, err := os.Stat(arch)
	if err != nil {
		return "", err
	}
	h := sha1.Sum([]byte(fmt.Sprintf("%s\x00%d\x00%d\x00%s", arch, fi.ModTime().UnixNano(), fi.Size(), inner)))
	ext := ""
	if e := extOf(name); e != "" && len(e) <= 8 && !strings.ContainsAny(e, `/\:*?"<>|`) {
		ext = "." + e
	}
	dest := filepath.Join(dir, hexenc.EncodeToString(h[:10])+ext)
	exMu.Lock()
	defer exMu.Unlock()
	if st, err := os.Stat(dest); err == nil && st.Mode().IsRegular() {
		now := time.Now()
		os.Chtimes(dest, now, now)
		return dest, nil
	}
	rc, err := openMember(arch, inner)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	part := dest + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, io.LimitReader(rc, aMaxExtract+1))
	cerr := out.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n > aMaxExtract {
		err = fmt.Errorf("this file is larger than the %d MB extraction limit", aMaxExtract>>20)
	}
	if err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, dest); err != nil {
		os.Remove(part)
		return "", err
	}
	trimCache(dir, dest)
	return dest, nil
}

type multiCloser struct {
	io.Reader
	closers []io.Closer
}

func (m *multiCloser) Close() error {
	var first error
	for _, c := range m.closers {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// openMember opens one member's contents for reading.
func openMember(arch, inner string) (io.ReadCloser, error) {
	base := filepath.Base(arch)
	k := archiveKind(base)
	norm := func(n string, bs bool) string {
		if bs {
			n = strings.ReplaceAll(n, "\\", "/")
		}
		return path.Clean("/" + n)[1:]
	}
	switch k {
	case kindZip:
		zr, err := zip.OpenReader(arch)
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if !f.FileInfo().IsDir() && norm(f.Name, true) == inner {
				if f.Flags&1 != 0 {
					zr.Close()
					return nil, errEncrypted
				}
				rc, err := f.Open()
				if err != nil {
					zr.Close()
					return nil, err
				}
				return &multiCloser{rc, []io.Closer{rc, zr}}, nil
			}
		}
		zr.Close()
		return nil, os.ErrNotExist
	case kindGz, kindBz2:
		f, err := os.Open(arch)
		if err != nil {
			return nil, err
		}
		if k == kindGz {
			gr, err := gzip.NewReader(f)
			if err != nil {
				f.Close()
				return nil, err
			}
			return &multiCloser{gr, []io.Closer{gr, f}}, nil
		}
		return &multiCloser{bzip2.NewReader(f), []io.Closer{f}}, nil
	default:
		f, err := os.Open(arch)
		if err != nil {
			return nil, err
		}
		src, err := tarSource(f, k)
		if err != nil {
			f.Close()
			return nil, err
		}
		closers := []io.Closer{f}
		if c, ok := src.(io.Closer); ok && src != io.Reader(f) {
			closers = append([]io.Closer{c}, closers...)
		}
		tr := tar.NewReader(src)
		for {
			h, err := tr.Next()
			if err != nil {
				f.Close()
				if err == io.EOF {
					return nil, os.ErrNotExist
				}
				return nil, err
			}
			if h.Typeflag == tar.TypeReg && norm(h.Name, false) == inner {
				return &multiCloser{tr, closers}, nil
			}
		}
	}
}

// trimCache deletes the oldest extracted files once the cache is over its limit (never keep).
func trimCache(dir, keep string) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fe struct {
		p    string
		size int64
		mod  time.Time
	}
	var fs []fe
	var total int64
	for _, de := range des {
		if fi, err := de.Info(); err == nil && fi.Mode().IsRegular() {
			fs = append(fs, fe{filepath.Join(dir, de.Name()), fi.Size(), fi.ModTime()})
			total += fi.Size()
		}
	}
	if total <= aCacheLimit {
		return
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].mod.Before(fs[j].mod) })
	for _, f := range fs {
		if total <= aCacheTarget {
			break
		}
		if f.p != keep && os.Remove(f.p) == nil {
			total -= f.size
		}
	}
}

// isVirtualDir reports whether p points into (or at) a browsable archive.
func isVirtualDir(p string) bool { _, _, ok := splitVirtual(p); return ok }
