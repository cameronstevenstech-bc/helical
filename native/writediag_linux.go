//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

type mountEntry struct {
	point, fstype, source string
	opts                  []string
}

// mountTable reads /proc/self/mountinfo (the mounts this program sees).
func mountTable() []mountEntry {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []mountEntry
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		sep := -1
		for i, x := range f {
			if x == "-" {
				sep = i
				break
			}
		}
		if sep < 6 || len(f) < sep+4 {
			continue
		}
		opts := strings.Split(f[5], ",")
		opts = append(opts, strings.Split(f[sep+3], ",")...) // the file system's own options
		out = append(out, mountEntry{point: unescapeMount(f[4]), fstype: f[sep+1], source: f[sep+2], opts: opts})
	}
	return out
}

// unescapeMount turns the octal escapes in mountinfo and fstab (\040 for a space) back into characters.
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// mountFor is the mount that holds dir: the one with the longest mount point that dir is under.
func mountFor(mounts []mountEntry, dir string) *mountEntry {
	var best *mountEntry
	for i := range mounts {
		m := &mounts[i]
		if m.point == dir || m.point == "/" || strings.HasPrefix(dir, m.point+"/") {
			if best == nil || len(m.point) >= len(best.point) {
				best = m
			}
		}
	}
	return best
}

func hasOpt(m *mountEntry, o string) bool {
	for _, x := range m.opts {
		if x == o {
			return true
		}
	}
	return false
}

// fsName is a person's name for a file system type.
func fsName(t string) string {
	switch t {
	case "vfat", "msdos":
		return "FAT32"
	case "exfat":
		return "exFAT"
	case "ntfs", "ntfs3", "fuseblk":
		return "NTFS"
	}
	return t
}

// noOwners: file systems with no Linux owners, whose owner is set when they are mounted (uid=, gid=).
func noOwners(t string) bool {
	switch t {
	case "vfat", "msdos", "exfat", "ntfs", "ntfs3", "fuseblk":
		return true
	}
	return false
}

// fstabHas reports whether /etc/fstab has a line mounting something at dir.
func fstabHas(dir string) bool {
	b, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return false
	}
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) >= 2 && !strings.HasPrefix(f[0], "#") && filepath.Clean(unescapeMount(f[1])) == dir {
			return true
		}
	}
	return false
}

// mountedElsewhere finds where a drive named like the folder (its label, or the last part of its mount point) is
// mounted, so "Go there" can take the person to it.
func mountedElsewhere(mounts []mountEntry, dir string) string {
	name := filepath.Base(dir)
	dev := ""
	if t, err := filepath.EvalSymlinks("/dev/disk/by-label/" + strings.ReplaceAll(name, " ", `\x20`)); err == nil {
		dev = t
	}
	for _, m := range mounts {
		if m.point == dir {
			continue
		}
		if dev != "" {
			if s, err := filepath.EvalSymlinks(m.source); err == nil && s == dev {
				return m.point
			}
		}
	}
	for _, m := range mounts {
		if m.point != dir && filepath.Base(m.point) == name && mountsUnder(m.point) {
			return m.point
		}
	}
	return ""
}

func ownerName(uid uint32) string {
	if u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10)); err == nil {
		return u.Username
	}
	return "user " + strconv.FormatUint(uint64(uid), 10)
}

func isEmptyDir(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	names, _ := f.Readdirnames(1)
	return len(names) == 0
}

// diagnoseWrite reports why dir cannot be written to, or nil when it can.
func diagnoseWrite(dir string) *writeProblem {
	dir = filepath.Clean(dir)
	aerr := unix.Access(dir, unix.W_OK)
	if aerr == nil {
		return nil
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return &writeProblem{body: fmt.Sprintf("%s cannot be reached: %s.", dir, friendly(err))}
	}
	mounts := mountTable()
	m := mountFor(mounts, dir)

	// a drive mounted read-only
	if errors.Is(aerr, syscall.EROFS) || (m != nil && hasOpt(m, "ro")) {
		body := "The drive at " + m.point + " (" + fsName(m.fstype) + ") is mounted read-only, so nothing can be written to it."
		switch {
		case m.fstype == "ntfs" || m.fstype == "ntfs3" || m.fstype == "fuseblk":
			body += " Windows may have left it marked as in use (Fast Startup or hibernation): shut Windows down fully, then plug the drive in again."
		case m.fstype == "vfat" || m.fstype == "exfat" || m.fstype == "msdos":
			body += " Check the stick or card for a write-protect switch. A file system error can also make Linux mount it read-only: check it with fsck."
		case m.fstype == "iso9660" || m.fstype == "udf" || m.fstype == "squashfs":
			body = "This is a " + m.fstype + " file system (a disc or image), which cannot be written to."
		}
		return &writeProblem{title: "The drive is read-only", body: body}
	}

	st, _ := fi.Sys().(*syscall.Stat_t)
	isMountPoint := m != nil && m.point == dir

	// an empty folder where a drive is usually mounted, with nothing mounted on it
	if !isMountPoint && mountsUnder(dir) && (m == nil || !mountsUnder(m.point)) {
		what := "a folder"
		if isEmptyDir(dir) {
			what = "an empty folder"
		}
		body := dir + " is " + what + " on your main disk"
		if st != nil {
			body += ", owned by " + ownerName(st.Uid)
		}
		body += ", so nothing can be written to it."
		wp := &writeProblem{title: "Nothing is mounted at " + dir}
		if where := mountedElsewhere(mounts, dir); where != "" {
			body += " The drive “" + filepath.Base(dir) + "” is mounted at " + where + "."
			wp.goTo = where
			if fstabHas(dir) {
				body += " Your /etc/fstab mounts it at " + dir + ": to use that place, unmount the drive (Dolphin: Unmount), then run: sudo mount " + quotePath(dir)
			}
		} else if fstabHas(dir) {
			body += " Your /etc/fstab mounts a drive here: plug it in, then run: sudo mount " + quotePath(dir)
		} else {
			body += " If it is a USB stick or drive, plug it in: your desktop usually mounts it under /run/media or /media."
		}
		wp.body = body
		return wp
	}

	if st != nil && int(st.Uid) != os.Getuid() {
		owner := ownerName(st.Uid)
		me, gid := os.Getuid(), os.Getgid()
		if m != nil && noOwners(m.fstype) {
			return &writeProblem{title: "This drive belongs to " + owner,
				body: fmt.Sprintf("%s is an %s drive mounted for %s. %s drives have no Linux owners, so chown cannot change this: "+
					"add uid=%d,gid=%d to its mount options (its line in /etc/fstab), then unmount it and mount it again.",
					m.point, fsName(m.fstype), owner, fsName(m.fstype), me, gid)}
		}
		body := fmt.Sprintf("%s belongs to %s (%s), and you can only write in folders that are yours or that allow it.", dir, owner, fi.Mode())
		if isMountPoint || mountsUnder(dir) || (m != nil && m.point != "/" && strings.HasPrefix(dir, m.point)) {
			body += " To make it yours, run: sudo chown " + ownerName(uint32(me)) + ": " + quotePath(dir)
		} else {
			body += " It is a system folder: choose a folder in your home folder instead."
		}
		return &writeProblem{title: "This folder belongs to " + owner, body: body}
	}
	if st != nil && fi.Mode().Perm()&0o200 == 0 {
		return &writeProblem{title: "This folder is not writable",
			body: fmt.Sprintf("%s is yours, but its permissions (%s) do not allow writing. To allow it, run: chmod u+w %s", dir, fi.Mode(), quotePath(dir))}
	}
	return &writeProblem{body: fmt.Sprintf("Helical cannot write in %s: %s.", dir, friendly(aerr))}
}
