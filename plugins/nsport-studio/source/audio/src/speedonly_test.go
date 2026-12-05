package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpeedOnlyModel(t *testing.T) {
	n := time.Now()
	last := 0.
	for _, v := range []float64{0, 1, 5, 20, 50, 80, 120} {
		d := speedOnlyModel(speedSample{KPH: v, Valid: true, At: n}, n, .35)
		if !d.Valid || d.RPM < last || d.Gain > .35 || d.RPM > 2200 {
			t.Fatal(d)
		}
		last = d.RPM
		t.Log(v, d.RPM, d.Gain)
	}
	s := speedSample{KPH: 20, Valid: true, At: n}
	if speedOnlyModel(s, n.Add(451*time.Millisecond), .35).Valid {
		t.Fatal("stale")
	}
	s.Valid = false
	if speedOnlyModel(s, n, .35).Valid {
		t.Fatal("invalid")
	}
}

type mockSpeedTransport struct {
	calls atomic.Int32
	t     *testing.T
}

func (m *mockSpeedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "GET" || r.URL.String() != speedURL {
		m.t.Errorf("unexpected request: %v", r.URL)
	}
	m.calls.Add(1)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"ok","data":[{"type":"velocityPrimaryHiRes","currentValue":20,"unit":"kmPerHour","isDisplayActivated":true}]}`)), Header: make(http.Header)}, nil
}
func TestSpeedOnlyMonitor(t *testing.T) {
	old := client
	m := &mockSpeedTransport{t: t}
	client = &http.Client{Transport: m}
	defer func() { client = old }()
	p := filepath.Join(t.TempDir(), "speed.jsonl")
	if err := runSpeedOnly("speed-monitor", 5, .35, false, p); err != nil {
		t.Fatal(err)
	}
	if m.calls.Load() < 20 {
		t.Fatal(m.calls.Load())
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, line := range lines {
		var d speedOnlyState
		if json.Unmarshal([]byte(line), &d) != nil || !d.Valid || d.RPM != 1090 {
			t.Fatal(line)
		}
	}
	t.Logf("%d GET speed only; %d valid log rows", m.calls.Load(), len(lines))
}
