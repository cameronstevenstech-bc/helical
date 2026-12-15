package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFTPSDebugLogLeavesOutThePassword(t *testing.T) {
	_, _ = ftpsTestServer(t)
	user, pw := os.Getenv("HELICAL_FTPS_USER"), os.Getenv("HELICAL_FTPS_PASS")
	if user == "" {
		t.Skip("no account")
	}
	log := filepath.Join(t.TempDir(), "d.txt")
	if err := openDebugLog(log); err != nil {
		t.Fatal(err)
	}
	defer func() { dbg = nil }()
	defer remoteDisconnectAll()
	if err := remoteConnect("ftps://"+user+"@localhost:2121", pw, ""); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	s := string(b)
	if strings.Contains(s, pw) || !strings.Contains(s, "PASS (left out)") || !strings.Contains(s, "ftp: USER "+user) || !strings.Contains(s, "ftp: 230") {
		t.Fatalf("log:\n%s", s)
	}
}
