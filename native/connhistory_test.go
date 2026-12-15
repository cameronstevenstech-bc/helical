package main

import (
	"errors"
	"fmt"
	"net/textproto"
	"testing"
)

func TestConnectHistory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for _, c := range []string{"pi@raspberrypi", "ftps://anonymous@spdf.gsfc.nasa.gov", "ftps://demo@test.rebex.net",
		"camerons@10.0.0.24", "ftps://anonymous@ftps.cs.brown.edu", "pi@raspberrypi"} {
		historyAdd(c)
	}
	if got := fmt.Sprint(historyFor("sftp")); got != "[pi@raspberrypi camerons@10.0.0.24]" {
		t.Fatalf("sftp %s", got)
	}
	if got := fmt.Sprint(historyFor("ftps-anon")); got != "[ftps.cs.brown.edu spdf.gsfc.nasa.gov]" {
		t.Fatalf("anon %s", got)
	}
	if got := fmt.Sprint(historyFor("ftps")); got != "[demo@test.rebex.net]" {
		t.Fatalf("ftps %s", got)
	}
	if got := fmt.Sprint(historyFilter(historyFor("ftps-anon"), "NASA")); got != "[spdf.gsfc.nasa.gov]" {
		t.Fatalf("filter %s", got)
	}
	if c := historyConn("ftps-anon", "spdf.gsfc.nasa.gov"); c != "ftps://anonymous@spdf.gsfc.nasa.gov" {
		t.Fatalf("conn %s", c)
	}
	for i := 0; i < 70; i++ {
		historyAdd(fmt.Sprintf("u@host%d", i))
	}
	if n := len(readHistory()); n != historyMax {
		t.Fatalf("kept %d", n)
	}
	historyRemove("u@host69")
	if historyFor("sftp")[0] != "u@host68" {
		t.Fatal("remove")
	}

	historyAdd("ftps://anonymous@spdf.gsfc.nasa.gov") // the 70 above pushed the older names out
	historyAdd("ftps://anonymous@ftps.cs.brown.edu")
	// the box: ↓ walks the matches of what was typed, ↑ back to it, Shift+Delete forgets one
	np := &namePrompt{kind: "connect", conn: "ftps-anon", hist: historyFor("ftps-anon"), text: "edu"}
	np.histStep(1)
	if np.text != "ftps.cs.brown.edu" {
		t.Fatalf("down: %q", np.text)
	}
	np.histStep(1) // only one match: stays
	if np.text != "ftps.cs.brown.edu" || np.histPos != 1 {
		t.Fatalf("down again: %q %d", np.text, np.histPos)
	}
	np.histStep(-1)
	if np.text != "edu" || np.histPos != 0 {
		t.Fatalf("up: %q", np.text)
	}
	np.histStep(1)
	np.histForget()
	if np.text != "edu" || len(historyFor("ftps-anon")) != 1 {
		t.Fatalf("forget: %q %v", np.text, historyFor("ftps-anon"))
	}
	np.insert('x')
	if np.histPos != 0 {
		t.Fatal("typing must leave the history")
	}

	// what counts as the server answering
	if serverAnswered("pi@host", errors.New("dial tcp: no such host")) {
		t.Fatal("no answer")
	}
	if !serverAnswered("ftps://a@b", &textproto.Error{Code: 530, Msg: "no"}) || !serverAnswered("pi@b", &loginNeeded{}) {
		t.Fatal("answered")
	}
	if serverAnswered("ftps://me@b", &loginNeeded{}) || !serverAnswered("ftps://me@b", &loginNeeded{Reason: "wrong"}) {
		t.Fatal("FTPS asks for the password before connecting")
	}
}
