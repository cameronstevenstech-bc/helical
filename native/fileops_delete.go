package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Delete removes files and folders for good: there is no trash. The caller asks "Are you sure?" first, with the counts
// from previewDelete. Links are removed, never followed. A folder goes with everything in it.

type delPreview struct {
	Files   int      `json:"files"` // files inside the folders, plus the files chosen
	Dirs    int      `json:"dirs"`  // the folders chosen and the folders inside them
	Bytes   int64    `json:"bytes"`
	Capped  bool     `json:"capped,omitempty"` // counting stopped early on a very large tree
	Refused []string `json:"refused,omitempty"`
}

const delPreviewCap = 200000

// deleteRefusal says why a path must not be deleted here ("" when it may be).
func deleteRefusal(p string) string {
	if isRemote(p) {
		return remoteDeleteRefusal(p)
	}
	if _, _, ok := splitVirtual(p); ok {
		return "it is inside an archive"
	}
	c := filepath.Clean(p)
	if !filepath.IsAbs(c) {
		return "it is not a full path"
	}
	if filepath.Dir(c) == c {
		return "it is the top of a drive"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && sameFilePath(c, home) {
		return "it is your home folder"
	}
	return ""
}

func sameFilePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, e1 := os.Stat(a)
	ib, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(ia, ib)
}

// delName is the name shown for a path in messages.
func delName(p string) string {
	if isRemote(p) {
		return remoteName(p)
	}
	return filepath.Base(p)
}

func isLinkMode(m fs.FileMode) bool { return m&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// previewDelete counts what deleting these paths would remove.
func previewDelete(ctx context.Context, paths []string) *delPreview {
	pv := &delPreview{}
	n := 0
	for _, p := range paths {
		if why := deleteRefusal(p); why != "" {
			pv.Refused = append(pv.Refused, delName(p)+": "+why)
			continue
		}
		if isRemote(p) {
			remotePreviewDelete(ctx, p, pv, &n)
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if !fi.IsDir() || isLinkMode(fi.Mode()) {
			pv.Files++
			pv.Bytes += fi.Size()
			continue
		}
		_ = filepath.WalkDir(p, func(q string, de fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if n++; n > delPreviewCap {
				pv.Capped = true
				return filepath.SkipAll
			}
			if de.IsDir() && !isLinkMode(de.Type()) {
				pv.Dirs++
				return nil
			}
			pv.Files++
			if info, e := de.Info(); e == nil {
				pv.Bytes += info.Size()
			}
			return nil
		})
	}
	return pv
}

// deleteItems removes the paths. What could not be removed is reported in Skipped and the rest still goes.
func deleteItems(ctx context.Context, paths []string) (*opResult, error) {
	res := &opResult{}
	if len(paths) == 0 {
		return res, fmt.Errorf("nothing to delete")
	}
	for _, p := range paths {
		if ctx.Err() != nil {
			res.skip("stopped before “%s”", delName(p))
			break
		}
		if why := deleteRefusal(p); why != "" {
			res.skip("“%s” was not deleted: %s", delName(p), why)
			continue
		}
		if isRemote(p) {
			if err := remoteDelete(ctx, p); err != nil {
				res.skip("“%s” could not be deleted: %s", delName(p), friendly(err))
				continue
			}
			res.Removed = append(res.Removed, p)
			res.Items++
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			res.skip("“%s” was not found", filepath.Base(p))
			continue
		}
		if fi.IsDir() && !isLinkMode(fi.Mode()) {
			err = os.RemoveAll(p)
		} else {
			err = os.Remove(p)
		}
		if err != nil {
			msg := err.Error()
			if i := strings.LastIndex(msg, ": "); i >= 0 {
				msg = msg[i+2:]
			}
			res.skip("“%s” could not be deleted: %s", filepath.Base(p), msg)
			continue
		}
		res.Removed = append(res.Removed, p)
		res.Items++
	}
	res.Moved = len(res.Removed)
	if len(res.Removed) == 0 {
		return res, fmt.Errorf("nothing was deleted")
	}
	return res, nil
}
