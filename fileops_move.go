package main

// Cut (move) and Send to Zip / Move to Zip. Both builds share this file. See the rules at the top of fileops.go.

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// within reports whether p is root or lies inside it (both already symlink-resolved where possible).
func within(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// moveInto moves every source into the folder dest. It renames when it can; across drives it copies, and removes
// the original only when everything under it was copied. Nothing in dest is overwritten.
func moveInto(ctx context.Context, dest string, sources []string) (*opResult, error) {
	if anyRemote(dest, sources) {
		return nil, errors.New("moving to or from a server is not available yet: copy, then delete the original")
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
	dirReal := resolved(dir)
	c := &copier{ctx: ctx, res: &opResult{Created: []string{}}, buf: make([]byte, 1<<20)}
	seen := map[string]bool{}
	for _, raw := range sources {
		if ctx.Err() != nil {
			return c.res, ctx.Err()
		}
		src, err := cleanAbs(raw)
		if err != nil || src == "" || seen[src] {
			continue
		}
		seen[src] = true
		if err := c.moveTop(dir, dirReal, src); err != nil {
			if ctx.Err() != nil {
				return c.res, ctx.Err()
			}
			c.res.skip("%s: %s", filepath.Base(src), friendly(err))
		}
	}
	return c.res, nil
}

func (c *copier) moveTop(dir, dirReal, src string) error {
	if _, inner, ok := splitVirtual(src); ok && inner != "" {
		return errors.New("files inside an archive cannot be moved; use Copy to take them out")
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if filepath.Dir(src) == dir || resolved(filepath.Dir(src)) == dirReal {
		return errors.New("is already in this folder")
	}
	if fi.IsDir() && within(resolved(src), dirReal) {
		return errors.New("a folder cannot be moved into itself")
	}
	name, renamed := uniqueName(dir, filepath.Base(src), fi.IsDir())
	dst := filepath.Join(dir, name)
	rerr := os.Rename(src, dst)
	if rerr == nil {
		c.done(dst, renamed)
		c.res.Moved++
		c.res.Removed = append(c.res.Removed, src)
		return nil
	}
	if errors.Is(rerr, fs.ErrPermission) || errors.Is(rerr, fs.ErrNotExist) {
		return rerr
	}
	// most likely another drive: copy, then remove the original only if every part was copied
	before := len(c.res.Skipped) + c.res.More
	if err := c.copyNode(src, dst, fi); err != nil {
		os.RemoveAll(dst) // a partly copied item is removed; the original was never touched
		return err
	}
	c.done(dst, renamed)
	if len(c.res.Skipped)+c.res.More != before {
		return errors.New("copied, but the original was kept because some of it could not be copied")
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("copied, but the original could not be removed (%s)", friendly(err))
	}
	c.res.Moved++
	c.res.Removed = append(c.res.Removed, src)
	return nil
}

// ---- zip ----

type zctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c zctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func zipBaseName(dir string, sources []string) string {
	if len(sources) == 1 {
		b := filepath.Base(sources[0])
		if fi, err := os.Lstat(sources[0]); err == nil && !fi.IsDir() {
			if e := filepath.Ext(b); e != "" && e != b {
				b = strings.TrimSuffix(b, e)
			}
		}
		return b + ".zip"
	}
	b := filepath.Base(dir)
	if b == "" || b == "." || b == string(filepath.Separator) || strings.HasSuffix(b, ":") || strings.HasSuffix(b, `:\`) {
		b = "archive"
	}
	return b + ".zip"
}

// zipInto puts every source into one new zip file in dest (never overwriting). Folders are stored with everything
// inside; symbolic links, devices and files inside archives are skipped and reported. With move set, the originals
// are removed afterwards, but only those that were stored completely and only after the finished zip was read back
// and every checksum matched.
func zipInto(ctx context.Context, dest string, sources []string, move bool) (*opResult, error) {
	if anyRemote(dest, sources) {
		return nil, errors.New("Send to Zip is not available for files on a server yet")
	}
	dir, err := realDir(dest)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, errors.New("nothing to zip")
	}
	if len(sources) > maxOpSources {
		return nil, errors.New("too many items to zip at once")
	}
	var srcs []string
	seen := map[string]bool{}
	for _, raw := range sources {
		if s, err := cleanAbs(raw); err == nil && s != "" && !seen[s] {
			seen[s] = true
			srcs = append(srcs, s)
		}
	}
	name, renamed := uniqueName(dir, zipBaseName(dir, srcs), false)
	final := filepath.Join(dir, name)
	part := final + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	res := &opResult{Created: []string{}}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(part)
		}
	}()
	zw := zip.NewWriter(f)
	used := map[string]bool{}
	type topInfo struct {
		src      string
		complete bool
	}
	var tops []topInfo
	var entries, files int
	buf := make([]byte, 1<<20)
	partReal, finalReal := resolved(part), final
	for _, src := range srcs {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if _, inner, isV := splitVirtual(src); isV && inner != "" {
			res.skip("%s: files inside an archive cannot be zipped here; copy them out first", filepath.Base(src))
			continue
		}
		fi, err := os.Lstat(src)
		if err != nil {
			res.skip("%s: %s", filepath.Base(src), friendly(err))
			continue
		}
		top := filepath.Base(src)
		for i := 2; used[strings.ToLower(top)]; i++ { // two items with one name (from different folders) stay apart
			top = fmt.Sprintf("%s (%d)", filepath.Base(src), i)
		}
		used[strings.ToLower(top)] = true
		complete := true
		note := func(format string, a ...any) { complete = false; res.skip(format, a...) }
		werr := filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if werr != nil {
				note("%s: %s", filepath.Base(p), friendly(werr))
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if p == part || p == finalReal || resolved(p) == partReal {
				return nil // the zip being written
			}
			rel, _ := filepath.Rel(src, p)
			zname := top
			if rel != "." {
				zname = top + "/" + filepath.ToSlash(rel)
			}
			info, err := d.Info()
			if err != nil {
				note("%s: %s", d.Name(), friendly(err))
				return nil
			}
			switch {
			case info.Mode()&fs.ModeSymlink != 0:
				note("%s: link skipped", d.Name())
			case info.IsDir():
				h := &zip.FileHeader{Name: zname + "/", Method: zip.Store, Modified: info.ModTime()}
				h.SetMode(info.Mode())
				if _, err := zw.CreateHeader(h); err != nil {
					return err
				}
				entries++
			case info.Mode().IsRegular():
				h, err := zip.FileInfoHeader(info)
				if err != nil {
					note("%s: %s", d.Name(), friendly(err))
					return nil
				}
				h.Name, h.Method = zname, zip.Deflate
				in, err := os.Open(p)
				if err != nil {
					note("%s: %s", d.Name(), friendly(err))
					return nil
				}
				w, err := zw.CreateHeader(h)
				if err != nil {
					in.Close()
					return err
				}
				n, err := io.CopyBuffer(w, zctxReader{ctx, in}, buf)
				in.Close()
				if err != nil {
					return err // a half-read file would make a bad zip: stop (cancel or disk trouble)
				}
				entries++
				files++
				res.Items++
				res.Bytes += n
			default:
				note("%s: not a regular file, skipped", d.Name())
			}
			return nil
		})
		if werr != nil {
			return res, werr
		}
		_ = fi
		tops = append(tops, topInfo{src, complete})
	}
	if entries == 0 {
		return res, errors.New("nothing could be zipped")
	}
	if err := zw.Close(); err != nil {
		return res, err
	}
	if err := f.Sync(); err != nil {
		return res, err
	}
	if err := f.Close(); err != nil {
		return res, err
	}
	// read the finished zip back: the entry count and every checksum must match before anything is renamed or removed
	if err := verifyZip(part, entries); err != nil {
		return res, fmt.Errorf("the zip did not verify (%s), so it was discarded and nothing was removed", err)
	}
	if err := os.Rename(part, final); err != nil {
		return res, err
	}
	ok = true
	res.Created = append(res.Created, final)
	if renamed {
		res.Renamed++
	}
	if move {
		fr := resolved(final)
		for _, t := range tops {
			if !t.complete {
				res.skip("%s: original kept (not everything in it was zipped)", filepath.Base(t.src))
				continue
			}
			if within(resolved(t.src), fr) {
				res.skip("%s: original kept (the zip is inside it)", filepath.Base(t.src))
				continue
			}
			if err := os.RemoveAll(t.src); err != nil {
				res.skip("%s: zipped, but the original could not be removed (%s)", filepath.Base(t.src), friendly(err))
				continue
			}
			res.Moved++
			res.Removed = append(res.Removed, t.src)
		}
	}
	return res, nil
}

func verifyZip(path string, want int) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) != want {
		return fmt.Errorf("%d entries, expected %d", len(zr.File), want)
	}
	for _, zf := range zr.File {
		if strings.HasSuffix(zf.Name, "/") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, rc) // the reader checks the CRC at the end of each file
		rc.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", zf.Name, err)
		}
	}
	return nil
}
