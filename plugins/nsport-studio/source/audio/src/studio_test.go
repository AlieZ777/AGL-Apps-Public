package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStudioSettings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"preset":4,"gain":5,"preview":true}`), 0600)
	c, e := readSettings(p)
	if e != nil || !c.Preview || c.Gain != 5 {
		t.Fatal(c, e)
	}
	a := &studio{ctx: context.Background(), cfg: c, configOK: true, phase: "monitor"}
	a.configure(c, true)
	if a.active || a.phase != "monitor" {
		t.Fatal("saved preview must not run")
	}
	c.Preview = false
	a.configure(c, true)
	c.Preview = true
	a.configure(c, true)
	if a.active || !strings.Contains(a.msg, "stationary") {
		t.Fatal("must reject invalid speed", a.msg)
	}
	a.configOK = false
	c.Preview = false
	a.configure(c, true)
	if a.active {
		t.Fatal("unexpected playback")
	}
	os.WriteFile(p, []byte(`{"preset":99,"gain":5}`), 0600)
	if _, e := readSettings(p); e == nil {
		t.Fatal("bad preset accepted")
	}
}
func TestStudioStationary(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		s    speedSample
		want bool
	}{{speedSample{KPH: 0, At: now, Valid: true}, true}, {speedSample{KPH: 1, At: now, Valid: true}, false}, {speedSample{KPH: 0, At: now.Add(-time.Second), Valid: true}, false}, {speedSample{KPH: 0, At: now, Valid: false}, false}} {
		if stationary(c.s, now) != c.want {
			t.Fatal(c)
		}
	}
}
func TestStudioWeb(t *testing.T) {
	a := &studio{ctx: context.Background(), cfg: defaults(), configOK: true, phase: "monitor", token: "abc"}
	h := a.handler()
	for _, tc := range []struct {
		method, path, host, token, body string
		code                            int
	}{{"GET", "/", "127.0.0.1:18765", "", "", 200}, {"GET", "/status", "bad.local", "", "", 403}, {"GET", "/status", "127.0.0.1:18765", "", "", 200}, {"POST", "/action", "127.0.0.1:18765", "", "{}", 403}, {"POST", "/action", "127.0.0.1:18765", "abc", `{"action":"preview","confirm":false}`, 400}, {"POST", "/action", "127.0.0.1:18765", "abc", `{"action":"preview","confirm":true,"preset":4,"gain":5}`, 409}, {"POST", "/action", "127.0.0.1:18765", "abc", `{"action":"stop"}`, 204}} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, strings.NewReader(tc.body))
		r.Header.Set("X-NSPORT-Token", tc.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
}

func TestStudioLiveKeyCompatibility(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	cases := []struct {
		raw  string
		live bool
	}{
		{`{"preset":4,"gain":5,"preview":false}`, false},
		{`{"preset":4,"gain":5,"preview":false,"live_test":true}`, false},
		{`{"preset":4,"gain":5,"preview":false,"livetest":true}`, false},
		{`{"preset":4,"gain":5,"preview":false,"livetest":false,"live_test":true}`, false},
	}
	for _, tc := range cases {
		if err := os.WriteFile(p, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		c, err := readSettings(p)
		if err != nil || c.Live != tc.live || c.tuning != defaultTuning() {
			t.Fatal(tc, c, err)
		}
	}
}
