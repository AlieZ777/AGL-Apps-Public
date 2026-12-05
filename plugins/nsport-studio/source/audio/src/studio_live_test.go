package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLiveSynthTelemetryTuning(t *testing.T) {
	var m liveSynth
	c := defaults()
	now := time.Now()
	seen := false
	for i := 0; i < 120; i++ {
		now = now.Add(50 * time.Millisecond)
		v := float64(i)
		if i > 90 {
			v = 90 - float64(i-90)*2
		}
		s := speedSample{KPH: v, At: now, Valid: true}
		p := powerSample{Sample: Sample{Value: 12, Unit: "kWhPerHour", Valid: true}, At: now}
		if i == 60 {
			c.Bass = 150
			c.Preset = 0
		}
		b, d := m.block(c, s, p, now)
		if !d.Valid || len(b) != liveBlockBytes {
			t.Fatal(d)
		}
		if d.Shift != "" {
			seen = true
		}
		for j := 0; j < len(b); j += 2 {
			q := int(int16(binary.LittleEndian.Uint16(b[j:])))
			if q > 3277 || q < -3277 {
				t.Fatal("peak", q)
			}
		}
	}
	if !seen {
		t.Fatal("no shift")
	}
	b, d := m.block(c, speedSample{}, powerSample{}, now)
	if d.Valid || !bytes.Equal(b, make([]byte, liveBlockBytes)) {
		t.Fatal("stale")
	}
}
func TestExternalModeRemoved(t *testing.T) {
	a := &studio{ctx: context.Background(), cfg: defaults(), configOK: true, phase: "monitor", token: "abc"}
	c := defaults()
	c.Live = true
	a.configure(c, true)
	if a.active || a.cfg.Live {
		t.Fatal("legacy external mode activated")
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:18765/live-chunk?session=0&after=0", nil)
	r.Header.Set("X-NSPORT-Token", "abc")
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}
