package main

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func decodePrefs(t *testing.T, body []byte) prefsView {
	t.Helper()
	var v prefsView
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSettingsRoundTripAndReset(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "cfg", "state.json")
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	defer func() { statePath = old }()

	s, err := newServer(config{Start: t.TempDir(), State: loadState()})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	s.setPort(ts.Listener.Addr().(*net.TCPAddr).Port)

	call := func(body string) (int, prefsView) {
		r := postJSON(t, ts.URL+"/api/settings", s.token, body)
		defer r.Body.Close()
		var v prefsView
		_ = json.NewDecoder(r.Body).Decode(&v)
		return r.StatusCode, v
	}
	if c, v := call(`{}`); c != 200 || v.ReduceMotion != nil || v.HighContrast || v.LimitInForce != defaultLimit || v.LimitFixed {
		t.Fatalf("defaults: %d %+v", c, v)
	}
	c, v := call(`{"set":{"reduceMotion":true,"highContrast":true,"limit":50000,"scale":150,"themeMatch":true}}`)
	if c != 200 || v.ReduceMotion == nil || !*v.ReduceMotion || !v.HighContrast || v.LimitInForce != 50000 || v.Scale != 150 || !v.ThemeMatch {
		t.Fatalf("set: %d %+v", c, v)
	}
	// remembered across a restart
	again := loadState().snapshot().Prefs
	if again.ReduceMotion == nil || !*again.ReduceMotion || again.Limit != 50000 || again.Scale != 150 || !again.HighContrast || !again.ThemeMatch {
		t.Fatalf("not persisted: %+v", again)
	}
	// "follow the system" is a stored null, distinct from false
	if _, v := call(`{"set":{"reduceMotion":false}}`); v.ReduceMotion == nil || *v.ReduceMotion {
		t.Fatalf("false lost: %+v", v)
	}
	if _, v := call(`{"set":{}}`); v.ReduceMotion != nil {
		t.Fatalf("null lost: %+v", v)
	}
	// values that are not offered are refused and change nothing
	call(`{"set":{"limit":50000}}`)
	for _, b := range []string{`{"set":{"limit":7}}`, `{"set":{"scale":999}}`, `{"set":{"limit":-1}}`} {
		if c, _ := call(b); c != 400 {
			t.Errorf("%s: %d", b, c)
		}
	}
	if _, v := call(`{}`); v.LimitInForce != 50000 {
		t.Fatalf("a refused change altered the setting: %+v", v)
	}
	// reset restores the defaults
	if _, v := call(`{"reset":true}`); v.LimitInForce != defaultLimit || v.HighContrast || v.ReduceMotion != nil || v.Scale != 0 || v.ThemeMatch {
		t.Fatalf("reset: %+v", v)
	}
	if r := postJSON(t, ts.URL+"/api/settings", "", `{}`); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
}

func TestSettingsLimitFromCommandLineWins(t *testing.T) {
	s, err := newServer(config{Start: t.TempDir(), Max: 123, MaxFixed: true})
	if err != nil {
		t.Fatal(err)
	}
	s.state.setPrefs(userPrefs{Limit: 50000})
	if s.limit() != 123 || !s.prefsView().LimitFixed {
		t.Fatalf("limit %d fixed %v", s.limit(), s.prefsView().LimitFixed)
	}
}

func TestSettingsDamagedFileIsSanitised(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "state.json")
	_ = os.WriteFile(cfg, []byte(`{"prefs":{"limit":3,"scale":77,"highContrast":true}}`), 0o600)
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	defer func() { statePath = old }()
	p := loadState().snapshot().Prefs
	if p.Limit != 0 || p.Scale != 0 || !p.HighContrast {
		t.Fatalf("%+v", p)
	}
}
