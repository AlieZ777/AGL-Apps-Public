package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type blockWriter func([]byte) (int, error)

func (w blockWriter) Write(b []byte) (int, error) { return w(b) }
func TestParkedTuneAndMovement(t *testing.T) {
	c := defaults()
	c.Gain = 1
	c.Preview = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "preview", active: true, cancel: cancel, s: speedSample{KPH: 0, Valid: true, At: time.Now()}}
	calls := 0
	maxBefore, maxAfter := 0, 0
	err := a.parkedInteractive(ctx, blockWriter(func(b []byte) (int, error) {
		calls++
		for i := 0; i < len(b); i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(b[i:])))
			if v < 0 {
				v = -v
			}
			if v > 3277 {
				t.Fatal("peak exceeds .10", v)
			}
			if calls <= 30 && v > maxBefore {
				maxBefore = v
			}
			if calls > 30 && v > maxAfter {
				maxAfter = v
			}
		}
		if calls == 30 {
			c.Gain = 10
			c.Preset = 0
			c.Bass = 140
			a.configure(c, true)
			if ctx.Err() != nil {
				t.Fatal("tuning cancelled preview")
			}
			if a.snapshot().Preset != "stock" {
				t.Fatal("preset unchanged")
			}
		}
		a.mu.Lock()
		a.s.At = time.Now()
		if calls == 90 {
			a.s.KPH = 2
		}
		a.mu.Unlock()
		return len(b), nil
	}))
	if calls != 90 || err == nil || !strings.Contains(err.Error(), "moving") || maxAfter <= maxBefore {
		t.Fatal(calls, err, maxBefore, maxAfter)
	}
}
func TestParkedCancelAndStale(t *testing.T) {
	for _, kind := range []string{"stale", "cancel", "config"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := defaults()
			c.Preview = true
			a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "preview", active: true, cancel: cancel, s: speedSample{Valid: true, At: time.Now()}}
			calls := 0
			err := a.parkedInteractive(ctx, blockWriter(func(b []byte) (int, error) {
				calls++
				switch kind {
				case "stale":
					a.s.At = time.Now().Add(-time.Second)
				case "cancel":
					c.Preview = false
					a.configure(c, true)
				case "config":
					a.configOK = false
				}
				return len(b), nil
			}))
			if err == nil || calls != 1 {
				t.Fatal(calls, err)
			}
		})
	}
}
func TestAudioDiagnosticsReadOnly(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path]++
		mu.Unlock()
		if r.Method != "GET" {
			t.Error("write method", r.Method)
		}
		if strings.Contains(r.URL.Path, "/sinks/") {
			http.Error(w, "unavailable", 503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "data": []any{map[string]any{"name": "VolumeEntertainment", "locked": true, "value": 5, "personalizationUser": "private"}, map[string]any{"name": "Other"}}})
	}))
	defer h.Close()
	got := audioDiagnosisAt(context.Background(), h.Client(), h.URL+"/audiomanagement/")
	if len(got) != 5 || len(got["volumesettings"].Rows) != 1 || got["volumesettings"].Rows[0]["locked"] != true || got["sinks"].Error != "HTTP 503" {
		t.Fatal(got)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "private") {
		t.Fatal("unnecessary field leaked")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 5 {
		t.Fatal(seen)
	}
}
func TestAudioStatusAuth(t *testing.T) {
	a := &studio{token: "abc"}
	r := httptest.NewRequest("GET", "http://127.0.0.1:18765/audio-status", nil)
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
