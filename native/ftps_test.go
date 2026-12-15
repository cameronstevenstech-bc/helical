package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFTPSNames(t *testing.T) {
	for _, c := range []struct{ typed, proto, want string }{
		{"pi@nas", "ftps", "ftps://pi@nas"},
		{"pi@nas:990", "ftps", "ftps://pi@nas:990"},
		{"nas", "ftps", ""}, // an account needs a user
		{"ftp.example.org", "ftps-anon", "ftps://anonymous@ftp.example.org"},
		{"bob@ftp.example.org", "ftps-anon", "ftps://anonymous@ftp.example.org"},
		{"ftps://ftp.example.org/pub", "sftp", "ftps://anonymous@ftp.example.org"},
		{"ftps://me@host:2121", "sftp", "ftps://me@host:2121"},
		{"sftp://pi@raspberrypi", "ftps", "pi@raspberrypi"},
		{"pi@raspberrypi", "sftp", "pi@raspberrypi"},
		{"host:99999", "ftps-anon", ""},
	} {
		got, hint := serverConn(c.typed, c.proto)
		if got != c.want || (got == "") != (hint != "") {
			t.Errorf("serverConn(%q, %s) = %q, %q; want %q", c.typed, c.proto, got, hint, c.want)
		}
	}
	conn, rp, ok := splitRemote("ftps://anonymous@ftp.example.org/pub/a b.txt")
	if !ok || conn != "ftps://anonymous@ftp.example.org" || rp != "/pub/a b.txt" {
		t.Fatalf("split: %q %q %v", conn, rp, ok)
	}
	if j := remoteJoin(conn, rp); j != "ftps://anonymous@ftp.example.org/pub/a b.txt" {
		t.Fatalf("join: %q", j)
	}
	if j := remoteJoin(conn, "/"); j != "ftps://anonymous@ftp.example.org/" {
		t.Fatalf("join root: %q", j)
	}
	if j := remoteJoin("pi@nas", "/x"); j != "sftp://pi@nas/x" {
		t.Fatalf("sftp join: %q", j)
	}
	s, err := ftpsSpec("ftps://ftp.example.org")
	if err != nil || s.User != "anonymous" || s.Port != 21 || s.Host != "ftp.example.org" {
		t.Fatalf("spec: %+v %v", s, err)
	}
	s, err = ftpsSpec("ftps://me@[::1]:990")
	if err != nil || s.User != "me" || s.Port != 990 || s.Host != "::1" {
		t.Fatalf("spec v6: %+v %v", s, err)
	}
	if !isAnonymous("Anonymous") || !isAnonymous("ftp") || isAnonymous("pi") {
		t.Fatal("isAnonymous")
	}
	// a password is asked for before anything is sent, except for anonymous
	var ln *loginNeeded
	if err := ftpsConnect("ftps://me@127.0.0.1:1", "", ""); !errors.As(err, &ln) || ln.User != "me" || ln.Port != 1 {
		t.Fatalf("want loginNeeded, got %v", err)
	}
}

// ftpsTestServer is a vsftpd started by hand for these tests (see HANDOVER: /tmp/ftpt). Skipped when absent.
func ftpsTestServer(t *testing.T) (conn, root string) {
	t.Helper()
	root = os.Getenv("HELICAL_FTPS_ROOT") // the anonymous root, to check results on disk
	addr := os.Getenv("HELICAL_FTPS_ADDR")
	cert := os.Getenv("HELICAL_FTPS_CERT")
	if root == "" || addr == "" || cert == "" {
		t.Skip("no FTPS test server (set HELICAL_FTPS_ADDR, HELICAL_FTPS_ROOT, HELICAL_FTPS_CERT)")
	}
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Skip("FTPS test server not running: ", err)
	}
	c.Close()
	b, err := os.ReadFile(cert)
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	cc, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cc)
	old := ftpsRootCAs
	ftpsRootCAs = pool
	t.Cleanup(func() { ftpsRootCAs = old })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	_, port, _ := net.SplitHostPort(addr)
	return "ftps://anonymous@localhost:" + port, root
}

func TestFTPSSelfSignedTrustedOnFirstUse(t *testing.T) {
	conn, _ := ftpsTestServer(t)
	ftpsRootCAs = x509.NewCertPool() // trusts no authority: the test server's certificate is "self-signed"
	defer remoteDisconnectAll()
	err := remoteConnect(conn, "", "")
	var cu *certUntrusted
	if !errors.As(err, &cu) || len(cu.Fingerprint) != 95 || !strings.Contains(cu.Reason, "self-signed") || cu.Subject != "localhost" {
		t.Fatalf("want certUntrusted, got %v", err)
	}
	if remoteConnected(conn) {
		t.Fatal("must not be connected before the person trusts it")
	}
	if err := remoteConnect(conn, "", "AA:BB"); !errors.As(err, &cu) {
		t.Fatalf("a different fingerprint must not be accepted, got %v", err)
	}
	if err := remoteConnect(conn, "", cu.Fingerprint); err != nil {
		t.Fatalf("trusted: %v", err)
	}
	// data connections pass the same check: list and read a file
	if _, _, _, err := remoteList(conn+"/", false, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := remoteFetch(conn + "/readme.txt"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(ftpsCertsFile())
	if err != nil || !strings.Contains(string(b), "localhost:") || !strings.Contains(string(b), cu.Fingerprint) {
		t.Fatalf("not remembered: %q %v", b, err)
	}
	remoteDisconnectAll()
	if err := remoteConnect(conn, "", ""); err != nil {
		t.Fatalf("remembered certificate: %v", err)
	}
	remoteDisconnectAll()
	// a different certificate for the same server is refused, trusted or not
	key := strings.TrimPrefix(conn, "ftps://anonymous@")
	if err := pinFTPSCert(key, "00:11:22"); err != nil {
		t.Fatal(err)
	}
	var cc *certChanged
	if err := remoteConnect(conn, "", ""); !errors.As(err, &cc) || cc.Fingerprint != cu.Fingerprint {
		t.Fatalf("want certChanged, got %v", err)
	}
	if err := remoteConnect(conn, "", cu.Fingerprint); !errors.As(err, &cc) {
		t.Fatalf("a changed certificate must not be accepted by trusting it again, got %v", err)
	}
	if b, _ := os.ReadFile(ftpsCertsFile()); strings.Count(string(b), "\n") != 1 {
		t.Fatalf("one line per server: %q", b)
	}
}

func TestFTPSWrongNameNeedsTrust(t *testing.T) {
	conn, _ := ftpsTestServer(t)
	conn = strings.Replace(conn, "localhost", "127.0.0.2", 1) // the certificate is for localhost and 127.0.0.1
	err := remoteConnect(conn, "", "")
	var cu *certUntrusted
	if !errors.As(err, &cu) || !strings.Contains(cu.Reason, "different name") {
		t.Fatalf("want a refusal, got %v", err)
	}
	remoteDisconnectAll()
}

func TestFTPSAnonymous(t *testing.T) {
	conn, root := ftpsTestServer(t)
	defer remoteDisconnectAll()
	if err := remoteConnect(conn, "", ""); err != nil {
		t.Fatal(err)
	}
	home, err := remoteHome(conn)
	if err != nil || home != conn+"/" {
		t.Fatalf("home %q %v", home, err)
	}
	es, _, _, err := remoteList(home, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]entry{}
	for _, e := range es {
		names[e.Name] = e
	}
	if !names["docs"].Dir || names["readme.txt"].Size != 16 || !names["pub"].Dir {
		t.Fatalf("listing: %+v", es)
	}
	fi, err := remoteStat(conn + "/readme.txt")
	if err != nil || fi.Size() != 16 || fi.IsDir() {
		t.Fatalf("stat %v %v", fi, err)
	}
	if _, err := remoteStat(conn + "/nothing-here"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	local, err := remoteFetch(conn + "/readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(local); string(b) != "hello from ftps\n" {
		t.Fatalf("fetched %q", b)
	}
	// write in pub
	pub := conn + "/pub"
	d, err := remoteMakeDir(pub, "New stuff")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remoteMakeDir(pub, "New stuff"); err == nil {
		t.Fatal("a second folder of the same name must be refused")
	}
	f, err := remoteMakeFile(d, "empty.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remoteMakeFile(d, "empty.txt"); err == nil {
		t.Fatal("a second file of the same name must be refused")
	}
	if _, err := os.Stat(filepath.Join(root, "pub", "New stuff", "empty.txt")); err != nil {
		t.Fatal(err)
	}
	r, err := remoteRename(f, "renamed.txt", false)
	if err != nil || !strings.HasSuffix(r, "/pub/New stuff/renamed.txt") {
		t.Fatalf("rename %q %v", r, err)
	}
	// copy in: a local folder with a file of some size
	src := t.TempDir()
	big := make([]byte, 3<<20+17)
	for i := range big {
		big[i] = byte(i * 7)
	}
	os.MkdirAll(filepath.Join(src, "album"), 0o755)
	os.WriteFile(filepath.Join(src, "album", "track.bin"), big, 0o644)
	res, err := copyIntoRemote(context.Background(), d, []string{filepath.Join(src, "album")})
	if err != nil || len(res.Skipped) > 0 {
		t.Fatalf("copy in: %v %+v", err, res)
	}
	got, err := os.ReadFile(filepath.Join(root, "pub", "New stuff", "album", "track.bin"))
	if err != nil || len(got) != len(big) || string(got) != string(big) {
		t.Fatalf("uploaded file differs: %d bytes, %v", len(got), err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(root, "pub", "New stuff", "album", ".*helical-part")); len(leftovers) > 0 {
		t.Fatalf("part files left: %v", leftovers)
	}
	// again: gets a (copy) name, never overwrites
	res, err = copyIntoRemote(context.Background(), d, []string{filepath.Join(src, "album")})
	if err != nil || len(res.Created) != 1 || !strings.HasSuffix(res.Created[0], "album (copy)") {
		t.Fatalf("second copy: %v %+v", err, res)
	}
	// server to server on the same connection (needs a second connection for the read)
	res, err = copyIntoRemote(context.Background(), pub, []string{d + "/album/track.bin"})
	if err != nil || len(res.Skipped) > 0 {
		t.Fatalf("server to server: %v %+v", err, res)
	}
	if fi, err := os.Stat(filepath.Join(root, "pub", "track.bin")); err != nil || fi.Size() != int64(len(big)) {
		t.Fatalf("server copy: %v %v", fi, err)
	}
	// copy out
	out := t.TempDir()
	c := &copier{ctx: context.Background(), res: &opResult{Created: []string{}}, buf: make([]byte, 1<<20)}
	if err := c.copyTopRemoteSource(out, d+"/album"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "album", "track.bin")); err != nil || string(b) != string(big) {
		t.Fatalf("copy out: %v", err)
	}
	// delete: refusals, then the folder and everything in it
	if why := remoteDeleteRefusal(conn + "/"); why == "" {
		t.Fatal("the top of the server must not be deletable")
	}
	pv := &delPreview{}
	n := 0
	remotePreviewDelete(context.Background(), d, pv, &n)
	if pv.Files != 3 || pv.Dirs != 3 {
		t.Fatalf("preview %+v", pv)
	}
	if err := remoteDelete(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if err := remoteDelete(context.Background(), pub+"/track.bin"); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(root, "pub")); len(left) != 0 {
		t.Fatalf("left in pub: %v", left)
	}
	// reading still works after the server drops the connection
	remotes.Lock()
	rc := remotes.m[conn]
	remotes.Unlock()
	rc.sc.(*ftpsRFS).c.Quit()
	if _, err := remoteStat(conn + "/readme.txt"); err != nil {
		t.Fatalf("after a drop: %v", err)
	}
	var _ io.Reader
}

func TestFTPSPassword(t *testing.T) {
	_, _ = ftpsTestServer(t)
	user, pw := os.Getenv("HELICAL_FTPS_USER"), os.Getenv("HELICAL_FTPS_PASS")
	if user == "" || pw == "" {
		t.Skip("no account on the FTPS test server (set HELICAL_FTPS_USER and HELICAL_FTPS_PASS)")
	}
	_, port, _ := net.SplitHostPort(os.Getenv("HELICAL_FTPS_ADDR"))
	conn := "ftps://" + user + "@localhost:" + port
	defer remoteDisconnectAll()
	var ln *loginNeeded
	if err := remoteConnect(conn, "", ""); !errors.As(err, &ln) || ln.Reason != "" {
		t.Fatalf("no password yet: want a plain request, got %v", err)
	}
	if err := remoteConnect(conn, "not-it", ""); !errors.As(err, &ln) || ln.Reason != "wrong" {
		t.Fatalf("wrong password: want Reason wrong, got %v", err)
	}
	if err := remoteConnect(conn, pw, ""); err != nil {
		t.Fatal(err)
	}
	home, err := remoteHome(conn)
	if err != nil || !strings.HasSuffix(home, "/"+user) {
		t.Fatalf("home %q %v", home, err)
	}
	f, err := remoteMakeFile(home, "from-helical.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := remoteDelete(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	// the password is kept for this run: a dropped connection comes back without asking
	remotes.Lock()
	rc := remotes.m[conn]
	remotes.Unlock()
	rc.kill()
	if _, err := remoteStat(home); err != nil {
		t.Fatalf("after a drop: %v", err)
	}
	remoteDisconnect(conn)
	if err := remoteConnect(conn, "", ""); !errors.As(err, &ln) {
		t.Fatalf("after Disconnect the password must be forgotten, got %v", err)
	}
}

func TestFTPSImplicitOn990(t *testing.T) {
	_, _ = ftpsTestServer(t)
	if os.Getenv("HELICAL_FTPS_IMPLICIT") == "" {
		t.Skip("no implicit-TLS test server on port 990 (set HELICAL_FTPS_IMPLICIT=1)")
	}
	conn := "ftps://anonymous@localhost:990"
	defer remoteDisconnectAll()
	if err := remoteConnect(conn, "", ""); err != nil {
		t.Fatal(err)
	}
	es, _, _, err := remoteList(conn+"/", false, 0)
	if err != nil || len(es) < 2 {
		t.Fatalf("%v %+v", err, es)
	}
	if local, err := remoteFetch(conn + "/readme.txt"); err != nil {
		t.Fatal(err)
	} else if b, _ := os.ReadFile(local); string(b) != "hello from ftps\n" {
		t.Fatalf("%q", b)
	}
}

func TestForgetServerAfterTheConnectionDied(t *testing.T) {
	conn, _ := ftpsTestServer(t)
	defer remoteDisconnectAll()
	if err := remoteConnect(conn, "", ""); err != nil {
		t.Fatal(err)
	}
	rememberServer(conn)
	remotes.Lock()
	rc := remotes.m[conn]
	remotes.Unlock()
	rc.kill() // the server went away
	listed := func() bool {
		for _, s := range serverList() {
			if s.Conn == conn {
				return true
			}
		}
		return false
	}
	if !listed() {
		t.Fatal("should be listed before Forget")
	}
	forgetServer(conn)
	if listed() {
		t.Fatal("still listed after Forget")
	}
}
