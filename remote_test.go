package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sshTestServer is a real SSH server with SFTP, in this process, on a loopback port. It serves the disk below root.
type sshTestServer struct {
	ln    net.Listener
	key   ssh.Signer
	extra []ssh.Signer // more host keys of other types
	root  string
	mu    sync.Mutex
	conns []net.Conn
}

func newSSHServer(t *testing.T, root string) *sshTestServer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ts := &sshTestServer{ln: ln, key: signer, root: root}
	go ts.serve()
	t.Cleanup(func() { ln.Close(); ts.dropAll() })
	return ts
}

func (ts *sshTestServer) port() int { return ts.ln.Addr().(*net.TCPAddr).Port }

func (ts *sshTestServer) dropAll() {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for _, c := range ts.conns {
		c.Close()
	}
	ts.conns = nil
}

func (ts *sshTestServer) serve() {
	for {
		nc, err := ts.ln.Accept()
		if err != nil {
			return
		}
		ts.mu.Lock()
		ts.conns = append(ts.conns, nc)
		key, extra := ts.key, ts.extra
		ts.mu.Unlock()
		cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if c.User() == "pi" && string(pw) == "secret" {
				return nil, nil
			}
			return nil, errors.New("no")
		}}
		cfg.AddHostKey(key)
		for _, k := range extra {
			cfg.AddHostKey(k)
		}
		go func() {
			_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
			if err != nil {
				nc.Close()
				return
			}
			go ssh.DiscardRequests(reqs)
			for nch := range chans {
				if nch.ChannelType() != "session" {
					_ = nch.Reject(ssh.UnknownChannelType, "no")
					continue
				}
				ch, in, err := nch.Accept()
				if err != nil {
					continue
				}
				go func() {
					for req := range in {
						ok := req.Type == "subsystem" && len(req.Payload) > 4 && string(req.Payload[4:]) == "sftp"
						_ = req.Reply(ok, nil)
						if ok {
							srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(ts.root))
							if err == nil {
								_ = srv.Serve()
							}
							ch.Close()
							return
						}
					}
				}()
			}
		}()
	}
}

// remoteEnv points every file the remote code touches at a temporary folder, with no keys and no agent.
func remoteEnv(t *testing.T) string {
	t.Helper()
	cfgDir := t.TempDir()
	t.Setenv("HOME", cfgDir)
	t.Setenv("SSH_AUTH_SOCK", "")
	oldCfg, oldKH, oldUKH, oldRec := sshConfigFile, knownHostsFile, userKnownHosts, recentFile
	sshConfigFile = func() string { return filepath.Join(cfgDir, "ssh_config") }
	knownHostsFile = func() string { return filepath.Join(cfgDir, "helical", "known_hosts") }
	userKnownHosts = func() string { return filepath.Join(cfgDir, "user_known_hosts") }
	recentFile = func() string { return filepath.Join(cfgDir, "helical", "servers.txt") }
	t.Cleanup(func() {
		remoteDisconnectAll()
		sshConfigFile, knownHostsFile, userKnownHosts, recentFile = oldCfg, oldKH, oldUKH, oldRec
	})
	return cfgDir
}

// connectTest goes through the whole first connection: password needed, wrong password, new fingerprint, accepted.
func connectTest(t *testing.T, ts *sshTestServer) string {
	t.Helper()
	conn := "pi@127.0.0.1:" + strconv.Itoa(ts.port())
	var ln *loginNeeded
	if _, _, _, err := remoteList(remoteJoin(conn, "/"), false, 0); !errors.As(err, &ln) || ln.Reason != "" || ln.User != "pi" {
		t.Fatalf("no password yet: want loginNeeded, got %v", err)
	}
	var hu *hostUnknown
	err := remoteConnect(conn, "secret", "")
	if !errors.As(err, &hu) || !strings.HasPrefix(hu.Fingerprint, "SHA256:") {
		t.Fatalf("first meeting: want hostUnknown, got %v", err)
	}
	if err := remoteConnect(conn, "secret", "SHA256:not-it"); !errors.As(err, &hu) {
		t.Fatalf("a different fingerprint must not be accepted: %v", err)
	}
	if err := remoteConnect(conn, "secret", hu.Fingerprint); err != nil {
		t.Fatalf("accepted fingerprint: %v", err)
	}
	return conn
}

func TestRemotePaths(t *testing.T) {
	for in, want := range map[string][2]string{
		"sftp://pi":              {"pi", "/"},
		"sftp://pi/":             {"pi", "/"},
		"sftp://pi/home/../etc/": {"pi", "/etc"},
		"sftp://a@h:22/x y/z":    {"a@h:22", "/x y/z"},
	} {
		c, p, ok := splitRemote(in)
		if !ok || c != want[0] || p != want[1] {
			t.Errorf("%s: %q %q %v", in, c, p, ok)
		}
	}
	for _, bad := range []string{"sftp://", "sftp:///x", "sftp://a b/x", "/home", "sftp://a\x00/"} {
		if _, _, ok := splitRemote(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if remoteJoin("pi", "/") != "sftp://pi/" || remoteJoin("pi", "/a/b") != "sftp://pi/a/b" {
		t.Error("remoteJoin")
	}
	if remoteParent("sftp://pi/a/b") != "sftp://pi/a" || remoteParent("sftp://pi/a") != "sftp://pi/" || remoteParent("sftp://pi/") != "" {
		t.Error("remoteParent")
	}
	cs := remoteCrumbs("sftp://pi/home/cam")
	if len(cs) != 3 || cs[0].Name != "pi" || cs[2].Path != "sftp://pi/home/cam" {
		t.Errorf("crumbs %+v", cs)
	}
}

func TestSSHConfig(t *testing.T) {
	d := remoteEnv(t)
	cfg := `# comment
Host pi raspberry
  HostName raspberrypi.local
  User cameron
Host web
  HostName example.org
  Port 2222
  IdentityFile ~/.ssh/web_key
Host *.lan !nas.lan
  User lanuser
Match host foo
  User nobody
Host *
  User fallback
`
	if err := os.WriteFile(filepath.Join(d, "ssh_config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sshConfigHosts(), ","); got != "pi,raspberry,web" {
		t.Fatalf("hosts: %s", got)
	}
	s, err := resolveSpec("pi")
	if err != nil || s.Host != "raspberrypi.local" || s.User != "cameron" || s.Port != 22 || s.Alias != "pi" {
		t.Fatalf("pi: %+v %v", s, err)
	}
	s, _ = resolveSpec("other@web")
	if s.Host != "example.org" || s.User != "other" || s.Port != 2222 || s.Keys[0] != filepath.Join(d, ".ssh", "web_key") {
		t.Fatalf("web: %+v", s)
	}
	s, _ = resolveSpec("box.lan")
	if s.User != "lanuser" {
		t.Fatalf("wildcard: %+v", s)
	}
	s, _ = resolveSpec("nas.lan")
	if s.User != "fallback" {
		t.Fatalf("negated pattern: %+v", s)
	}
	s, _ = resolveSpec("u@[::1]:2200")
	if s.Host != "::1" || s.Port != 2200 || s.User != "u" {
		t.Fatalf("ipv6: %+v", s)
	}
	if _, err := resolveSpec("h:99999"); err == nil {
		t.Fatal("bad port accepted")
	}
}

func TestRemoteLoginAndHostKey(t *testing.T) {
	d := remoteEnv(t)
	ts := newSSHServer(t, t.TempDir())
	conn := connectTest(t, ts)
	b, err := os.ReadFile(filepath.Join(d, "helical", "known_hosts"))
	if err != nil || !strings.Contains(string(b), "[127.0.0.1]:"+strconv.Itoa(ts.port())) {
		t.Fatalf("fingerprint not saved: %q %v", b, err)
	}
	if fi, _ := os.Stat(filepath.Join(d, "helical", "known_hosts")); fi.Mode().Perm() != 0o600 {
		t.Errorf("known_hosts mode %v", fi.Mode().Perm())
	}
	if got := recentServers(); len(got) != 1 || got[0] != conn {
		t.Fatalf("recent: %v", got)
	}
	// no password anywhere on disk
	_ = filepath.Walk(d, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "secret") {
				t.Errorf("password found in %s", p)
			}
		}
		return nil
	})
	// a dropped connection comes back with the password from this run
	ts.dropAll()
	if _, _, _, err := remoteList(remoteJoin(conn, "/"), false, 0); err != nil {
		// the first call may race with the drop being noticed; a second must work
		if _, _, _, err = remoteList(remoteJoin(conn, "/"), false, 0); err != nil {
			t.Fatalf("reconnect: %v", err)
		}
	}
	// disconnect forgets the password: the next use asks again
	remoteDisconnect(conn)
	var ln *loginNeeded
	if _, _, _, err := remoteList(remoteJoin(conn, "/"), false, 0); !errors.As(err, &ln) {
		t.Fatalf("after disconnect: %v", err)
	}
	// a wrong password says so
	if err := remoteConnect(conn, "wrong", ""); !errors.As(err, &ln) || ln.Reason != "wrong" {
		t.Fatalf("wrong password: %v", err)
	}
	// the server's key changes: refused, even with a password, and even if the page sends the new fingerprint
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	ns, _ := ssh.NewSignerFromKey(priv)
	ts.mu.Lock()
	ts.key = ns
	ts.mu.Unlock()
	var hc *hostChanged
	err = remoteConnect(conn, "secret", "")
	if !errors.As(err, &hc) || !strings.Contains(hc.Error(), "changed") {
		t.Fatalf("changed key: %v", err)
	}
	if err := remoteConnect(conn, "secret", fingerprint(ns.PublicKey())); !errors.As(err, &hc) {
		t.Fatalf("changed key accepted by sending its fingerprint: %v", err)
	}
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRemoteFileOps(t *testing.T) {
	remoteEnv(t)
	srv := t.TempDir() // the "server's" disk
	ts := newSSHServer(t, srv)
	conn := connectTest(t, ts)
	R := func(p string) string { return remoteJoin(conn, filepath.ToSlash(filepath.Join(srv, p))) }
	writeTree(t, srv, map[string]string{"music/a.mp3": "aaaa", "music/sub/b.txt": "bb", ".hidden": "h", "doc.txt": "hello"})
	_ = os.Symlink("doc.txt", filepath.Join(srv, "link.txt"))

	// listing
	es, _, _, err := remoteList(R(""), false, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "music,doc.txt,link.txt" {
		t.Fatalf("list: %v", names)
	}
	if !es[0].Dir || es[1].Size != 5 || !es[2].Link || es[2].Size != 5 || es[1].Path != R("doc.txt") {
		t.Fatalf("entries: %+v", es)
	}
	if es, _, _, _ := remoteList(R(""), true, 0); len(es) != 4 {
		t.Fatalf("hidden: %d", len(es))
	}
	if es, _, tr, _ := remoteList(R(""), false, 2); len(es) != 2 || !tr {
		t.Fatal("limit")
	}

	// preview: a temporary copy with the same name; a change on the server is fetched again
	lp, err := realFile(R("doc.txt"))
	if err != nil || filepath.Base(lp) != "doc.txt" {
		t.Fatalf("fetch: %s %v", lp, err)
	}
	if b, _ := os.ReadFile(lp); string(b) != "hello" {
		t.Fatalf("fetched %q", b)
	}
	writeTree(t, srv, map[string]string{"doc.txt": "hello again"})
	lp, _ = realFile(R("doc.txt"))
	if b, _ := os.ReadFile(lp); string(b) != "hello again" {
		t.Fatalf("refetch %q", b)
	}

	// new folder, new file, rename (never over something)
	if p, err := makeDir(R(""), "New"); err != nil || p != R("New") {
		t.Fatalf("mkdir %s %v", p, err)
	}
	if _, err := makeDir(R(""), "New"); err == nil {
		t.Fatal("mkdir over existing")
	}
	if p, err := makeFile(R("New"), "notes", "md", false); err != nil || p != R("New/notes.md") {
		t.Fatalf("newfile %s %v", p, err)
	}
	if _, err := makeFile(R("New"), "notes", "md", false); err == nil {
		t.Fatal("newfile over existing")
	}
	if _, err := renameItem(R("New/notes.md"), "doc.txt", false); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := renameItem(R("New/doc.txt"), "../escape", false); err == nil {
		t.Fatal("rename with a slash")
	}
	writeTree(t, srv, map[string]string{"New/other.txt": "o"})
	if _, err := renameItem(R("New/other.txt"), "doc.txt", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("rename over existing: %v", err)
	}

	// download: server -> this computer, folders with links, and "(copy)" names
	local := t.TempDir()
	writeTree(t, local, map[string]string{"doc.txt": "mine"})
	res, err := copyInto(context.Background(), local, []string{R("music"), R("doc.txt"), R("link.txt")})
	if err != nil || len(res.Skipped) != 0 || len(res.Created) != 3 || res.Renamed != 1 {
		t.Fatalf("download: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(local, "music", "sub", "b.txt")); string(b) != "bb" {
		t.Fatal("download content")
	}
	if b, _ := os.ReadFile(filepath.Join(local, "doc.txt")); string(b) != "mine" {
		t.Fatal("download overwrote")
	}
	if b, _ := os.ReadFile(filepath.Join(local, "doc (copy).txt")); string(b) != "hello again" {
		t.Fatal("download copy name")
	}
	if tgt, err := os.Readlink(filepath.Join(local, "link.txt")); err != nil || tgt != "doc.txt" {
		t.Fatalf("link copied as %q %v", tgt, err)
	}

	// upload: this computer -> server, with "(copy)" names, and no part files left
	writeTree(t, local, map[string]string{"up/one.txt": "1", "up/deep/two.txt": "22"})
	res, err = copyInto(context.Background(), R("New"), []string{filepath.Join(local, "up"), filepath.Join(local, "doc.txt")})
	if err != nil || len(res.Skipped) != 0 || len(res.Created) != 2 || res.Created[0] != R("New/up") {
		t.Fatalf("upload: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(srv, "New", "up", "deep", "two.txt")); string(b) != "22" {
		t.Fatal("upload content")
	}
	if b, _ := os.ReadFile(filepath.Join(srv, "New", "doc (copy).txt")); string(b) != "mine" {
		t.Fatal("upload copy name")
	}
	_ = filepath.Walk(srv, func(p string, fi os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".helical-part") {
			t.Errorf("part file left: %s", p)
		}
		return nil
	})

	// server -> same server, and a folder into itself
	if res, err := copyInto(context.Background(), R("New"), []string{R("music")}); err != nil || len(res.Created) != 1 {
		t.Fatalf("server to server: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(srv, "New", "music", "a.mp3")); string(b) != "aaaa" {
		t.Fatal("server to server content")
	}
	if res, _ := copyInto(context.Background(), R("music/sub"), []string{R("music")}); len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "into itself") {
		t.Fatalf("into itself: %+v", res)
	}

	// not available yet: they say so instead of failing oddly
	if _, err := moveInto(context.Background(), local, []string{R("doc.txt")}); err == nil || !strings.Contains(err.Error(), "server") {
		t.Fatalf("move: %v", err)
	}
	if _, err := zipInto(context.Background(), local, []string{R("doc.txt")}, false); err == nil {
		t.Fatal("zip")
	}
	if _, err := makePlaylistNamed(context.Background(), R("music"), []string{R("music/a.mp3")}, "", false); err == nil {
		t.Fatal("playlist")
	}

	// delete: counts first, refuses the top of the server and the home folder, links removed not followed
	pv := previewDelete(context.Background(), []string{R("New"), remoteJoin(conn, "/"), R("link.txt")})
	if pv.Dirs < 5 || pv.Files < 6 || len(pv.Refused) != 1 {
		t.Fatalf("preview: %+v", pv)
	}
	res, err = deleteItems(context.Background(), []string{R("New"), R("link.txt")})
	if err != nil || res.Items != 2 {
		t.Fatalf("delete: %+v %v", res, err)
	}
	if _, err := os.Lstat(filepath.Join(srv, "New")); !os.IsNotExist(err) {
		t.Fatal("folder still there")
	}
	if _, err := os.Stat(filepath.Join(srv, "doc.txt")); err != nil {
		t.Fatal("deleting the link removed its target")
	}
	remotes.Lock()
	home := remotes.m[conn].home
	remotes.Unlock()
	if why := deleteRefusal(remoteJoin(conn, home)); why == "" {
		t.Fatal("home folder on the server not refused")
	}
}

// TestRemoteHTTP checks that the page is told to ask for a password.
func TestRemoteHTTP(t *testing.T) {
	remoteEnv(t)
	srv := t.TempDir()
	ts := newSSHServer(t, srv)
	writeTree(t, srv, map[string]string{"x.txt": "x"})
	s, hs := testServer(t, t.TempDir())
	url := hs.URL
	conn := "pi@127.0.0.1:" + strconv.Itoa(ts.port())
	get := func(p string) (int, map[string]any) { return getJSONMap(t, s, url+p) }
	code, j := get("/api/list?path=" + urlq(remoteJoin(conn, srv)))
	if code != 401 || j["error"] != "need_login" || j["user"] != "pi" {
		t.Fatalf("list before login: %d %v", code, j)
	}
	code, j = postJSONMap(t, s, url+"/api/servers/connect", `{"conn":"`+conn+`","password":"secret"}`)
	if code != 409 || j["error"] != "host_unknown" {
		t.Fatalf("connect: %d %v", code, j)
	}
	fp := j["fingerprint"].(string)
	code, j = postJSONMap(t, s, url+"/api/servers/connect", `{"conn":"`+conn+`","password":"secret","trust":"`+fp+`"}`)
	if code != 200 || !strings.HasPrefix(j["path"].(string), "sftp://"+conn+"/") {
		t.Fatalf("connect trusted: %d %v", code, j)
	}
	code, j = get("/api/list?path=" + urlq(remoteJoin(conn, srv)))
	if code != 200 || len(j["entries"].([]any)) != 1 || j["hasParent"] != true {
		t.Fatalf("list: %d %v", code, j)
	}
	code, j = get("/api/list?flatten=1&path=" + urlq(remoteJoin(conn, srv)))
	if code != 400 || j["error"] != "not_on_server" {
		t.Fatalf("flatten: %d %v", code, j)
	}
	code, j = get("/api/servers")
	if code != 200 || !strings.Contains(toJSON(j), `"connected":true`) {
		t.Fatalf("servers: %v", j)
	}
	// preview through /api/file
	r := getRaw(t, s, url+"/api/file?path="+urlq(remoteJoin(conn, srv+"/x.txt")))
	if r.StatusCode != 415 { // a .txt is not a streamed preview kind; reaching that check proves the fetch worked
		t.Fatalf("file: %d", r.StatusCode)
	}
	code, _ = postJSONMap(t, s, url+"/api/servers/connect", `{"conn":"bad name"}`)
	if code != 400 {
		t.Fatalf("bad conn: %d", code)
	}
	code, j = postJSONMap(t, s, url+"/api/servers/disconnect", `{"conn":"`+conn+`","forget":true}`)
	if code != 200 || strings.Contains(toJSON(j), conn) {
		t.Fatalf("disconnect/forget: %d %v", code, j)
	}
}

func urlq(s string) string { return neturl.QueryEscape(s) }

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func decodeMap(t *testing.T, r *http.Response) (int, map[string]any) {
	t.Helper()
	defer r.Body.Close()
	m := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&m)
	return r.StatusCode, m
}

func getJSONMap(t *testing.T, s *server, url string) (int, map[string]any) {
	return decodeMap(t, get(t, url, s.token, ""))
}

func postJSONMap(t *testing.T, s *server, url, body string) (int, map[string]any) {
	return decodeMap(t, postJSON(t, url, s.token, body))
}

func getRaw(t *testing.T, s *server, url string) *http.Response {
	r := get(t, url, s.token, "")
	r.Body.Close()
	return r
}

// TestRemoteHostKeyType: a server with several host keys shows its ED25519 one (as ssh does), and a key type that
// ~/.ssh/known_hosts already holds for it is used without asking.
func TestRemoteHostKeyType(t *testing.T) {
	d := remoteEnv(t)
	ts := newSSHServer(t, t.TempDir())
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rs, _ := ssh.NewSignerFromKey(rsaKey)
	ts.mu.Lock()
	ts.extra = []ssh.Signer{rs}
	ts.mu.Unlock()
	conn := "pi@127.0.0.1:" + strconv.Itoa(ts.port())
	var hu *hostUnknown
	if err := remoteConnect(conn, "secret", ""); !errors.As(err, &hu) || hu.KeyType != ssh.KeyAlgoED25519 || hu.Fingerprint != fingerprint(ts.key.PublicKey()) {
		t.Fatalf("want the ED25519 key first, got %v", err)
	}
	// ssh saved only the RSA key: that one is asked for, and it matches, so no question
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:" + strconv.Itoa(ts.port()))}, rs.PublicKey())
	if err := os.WriteFile(filepath.Join(d, "user_known_hosts"), []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := remoteConnect(conn, "secret", ""); err != nil {
		t.Fatalf("a server known to ssh by its RSA key: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, "helical", "known_hosts")); err == nil {
		t.Fatal("nothing should have been added to helical's own file")
	}
}
