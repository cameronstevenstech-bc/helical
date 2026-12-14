package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSFTPAfterServerRework runs the main SFTP operations through the rfs interface shared with FTPS, against a
// test SSH server (HELICAL_SFTP_ADDR, user and password). Skipped when there is none.
func TestSFTPAfterServerRework(t *testing.T) {
	addr, user, pw := os.Getenv("HELICAL_SFTP_ADDR"), os.Getenv("HELICAL_SFTP_USER"), os.Getenv("HELICAL_SFTP_PASS")
	if addr == "" || user == "" || pw == "" {
		t.Skip("no SFTP test server (set HELICAL_SFTP_ADDR, HELICAL_SFTP_USER, HELICAL_SFTP_PASS)")
	}
	if c, err := net.DialTimeout("tcp", addr, time.Second); err != nil {
		t.Skip("SFTP test server not running: ", err)
	} else {
		c.Close()
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	conn := user + "@" + addr
	defer remoteDisconnectAll()
	err := remoteConnect(conn, pw, "")
	var hu *hostUnknown
	if errors.As(err, &hu) {
		err = remoteConnect(conn, pw, hu.Fingerprint)
	}
	if err != nil {
		t.Fatal(err)
	}
	home, err := remoteHome(conn)
	if err != nil || !strings.HasPrefix(home, "sftp://"+conn+"/") {
		t.Fatalf("home %q %v", home, err)
	}
	d, err := remoteMakeDir(home, "helical-rework-test")
	if err != nil {
		t.Fatal(err)
	}
	defer remoteDelete(context.Background(), d)
	f, err := remoteMakeFile(d, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remoteRename(f, "b.txt", false); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	os.WriteFile(src+"/c.bin", make([]byte, 200000), 0o644)
	if res, err := copyIntoRemote(context.Background(), d, []string{src + "/c.bin"}); err != nil || len(res.Skipped) > 0 {
		t.Fatalf("copy in %v %+v", err, res)
	}
	es, _, _, err := remoteList(d, true, 0)
	if err != nil || len(es) != 2 {
		t.Fatalf("list %v %+v", err, es)
	}
	pv := &delPreview{}
	n := 0
	remotePreviewDelete(context.Background(), d, pv, &n)
	if pv.Files != 2 || pv.Dirs != 1 || pv.Bytes != 200000 {
		t.Fatalf("preview %+v", pv)
	}
	if err := remoteDelete(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if _, err := remoteStat(d); err == nil {
		t.Fatal("still there")
	}
}
