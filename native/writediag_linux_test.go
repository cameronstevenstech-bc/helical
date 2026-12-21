//go:build linux

package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestUnescapeMount(t *testing.T) {
	if got := unescapeMount(`/run/media/me/DATA\040DRIVE\04001`); got != "/run/media/me/DATA DRIVE 01" {
		t.Errorf("got %q", got)
	}
	if got := unescapeMount(`/plain`); got != "/plain" {
		t.Errorf("got %q", got)
	}
}

func TestMountFor(t *testing.T) {
	ms := []mountEntry{{point: "/"}, {point: "/mnt"}, {point: "/mnt/a b"}, {point: "/mnt/ab"}}
	for dir, want := range map[string]string{"/mnt/a b/x": "/mnt/a b", "/mnt/abc": "/mnt", "/mnt/ab": "/mnt/ab", "/home": "/"} {
		if m := mountFor(ms, dir); m == nil || m.point != want {
			t.Errorf("%s: got %+v, want %s", dir, m, want)
		}
	}
}

func TestFriendlyDriveErrors(t *testing.T) {
	for err, want := range map[error]string{
		syscall.EFBIG:  "4 GB",
		syscall.ENOSPC: "full",
		syscall.EROFS:  "read-only",
		syscall.EINVAL: "refuse : ?",
	} {
		if got := friendly(&os.PathError{Op: "open", Path: "x", Err: err}); !strings.Contains(got, want) {
			t.Errorf("%v: %q lacks %q", err, got, want)
		}
	}
	if fatBadChars(`a:b?c:d`) != ":?" || fatBadChars("fine.txt") != "" {
		t.Error("fatBadChars")
	}
	if !mountsUnder("/mnt/GreenStick") || mountsUnder("/mnt") || mountsUnder("/home/me") || !mountsUnder("/run/media/me/X") {
		t.Error("mountsUnder")
	}
}

// TestDiagnoseWriteScenarios needs an ordinary user (helicaltest) and these, set up by root; it is skipped otherwise:
//
//	mkdir -p /mnt/GreenStick /mnt/RootDrive /run/media/helicaltest/{GreenStick,RO} /tmp/wd/{rootowned,mine,mine-ro}
//	mount -t tmpfs -o uid=helicaltest gs /run/media/helicaltest/GreenStick
//	mount -t tmpfs -o ro rodrive /run/media/helicaltest/RO
//	mount -t tmpfs -o mode=755 rootdrive /mnt/RootDrive
//	chown helicaltest /tmp/wd/mine /tmp/wd/mine-ro; chmod 555 /tmp/wd/mine-ro
//
// then: go test -c, and run the binary as helicaltest with HELICAL_WRITEDIAG=1.
func TestDiagnoseWriteScenarios(t *testing.T) {
	if os.Getuid() == 0 || os.Getenv("HELICAL_WRITEDIAG") == "" {
		t.Skip("set HELICAL_WRITEDIAG=1 and run as an ordinary user with the test folders set up")
	}
	cases := []struct {
		dir, title, body, goTo string
	}{
		{"/mnt/GreenStick", "Nothing is mounted at /mnt/GreenStick", "an empty folder on your main disk, owned by root", "/run/media/helicaltest/GreenStick"},
		{"/run/media/helicaltest/RO", "The drive is read-only", "mounted read-only", ""},
		{"/mnt/RootDrive", "This folder belongs to root", "sudo chown helicaltest: /mnt/RootDrive", ""},
		{"/tmp/wd/rootowned", "This folder belongs to root", "system folder", ""},
		{"/tmp/wd/mine-ro", "This folder is not writable", "chmod u+w /tmp/wd/mine-ro", ""},
	}
	for _, c := range cases {
		wp := diagnoseWrite(c.dir)
		if wp == nil {
			t.Errorf("%s: no problem found", c.dir)
			continue
		}
		t.Logf("%s\n  %s\n  %s\n  go to: %q", c.dir, wp.title, wp.body, wp.goTo)
		if wp.title != c.title || !strings.Contains(wp.body, c.body) || wp.goTo != c.goTo {
			t.Errorf("%s: got %q / %q / %q", c.dir, wp.title, wp.body, wp.goTo)
		}
	}
	for _, ok := range []string{"/tmp/wd/mine", "/run/media/helicaltest/GreenStick"} {
		if wp := diagnoseWrite(ok); wp != nil {
			t.Errorf("%s is writable, got %+v", ok, wp)
		}
	}
}
