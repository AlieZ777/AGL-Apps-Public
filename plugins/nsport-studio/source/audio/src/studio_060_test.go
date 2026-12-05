package main

import (
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func TestRoadSavedAndMovingStartRejected(t *testing.T) {
	c := defaults()
	c.Road = true
	a := &studio{ctx: context.Background(), cfg: c, configOK: true, phase: "monitor"}
	a.configure(c, true)
	if a.active {
		t.Fatal("saved flag started session")
	}
	c.Road = false
	a.configure(c, true)
	a.s = speedSample{KPH: 12, At: time.Now(), Valid: true}
	c.Road = true
	a.configure(c, true)
	if a.active || !strings.Contains(a.msg, "stationary") {
		t.Fatal(a.msg)
	}
	c.Road = false
	a.configure(c, true)
	c.Preview = true
	c.Road = true
	a.configure(c, true)
	if a.active || !strings.Contains(a.msg, "Conflicting") {
		t.Fatal(a.msg)
	}
}
func TestRoadPCMRealtimeTuneStop(t *testing.T) {
	c := defaults()
	c.Road = true
	c.Gain = 5
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "road", active: true, road: true, cancel: cancel, s: speedSample{Valid: true, At: time.Now()}}
	calls := 0
	maxBefore, maxAfter := 0, 0
	err := a.roadPCM(ctx, blockWriter(func(b []byte) (int, error) {
		calls++
		if len(b) != liveBlockBytes {
			t.Fatal(len(b))
		}
		for j := 0; j < len(b); j += 2 {
			q := int(int16(binary.LittleEndian.Uint16(b[j:])))
			if q < 0 {
				q = -q
			}
			if q > 11469 {
				t.Fatal("peak", q)
			}
			if calls <= 8 && q > maxBefore {
				maxBefore = q
			}
			if calls > 8 && q > maxAfter {
				maxAfter = q
			}
		}
		a.mu.Lock()
		a.s = speedSample{KPH: float64(calls) * 3, Valid: true, At: time.Now()}
		a.mu.Unlock()
		if calls == 8 {
			c.Gain = 35
			c.Preset = 0
			c.Bass = 150
			a.configure(c, true)
			if ctx.Err() != nil {
				t.Fatal("tuning stopped")
			}
		}
		if calls == 16 {
			c.Road = false
			a.configure(c, true)
		}
		return len(b), nil
	}))
	if err == nil || calls != 16 || maxAfter <= maxBefore || a.snapshot().Preset != "stock" {
		t.Fatal(err, calls, maxBefore, maxAfter, a.snapshot().Preset)
	}
}
func TestRoadPCMStaleStops(t *testing.T) {
	c := defaults()
	c.Road = true
	a := &studio{cfg: c, configOK: true, s: speedSample{KPH: 15, Valid: true, At: time.Now()}}
	calls := 0
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := a.roadPCM(ctx, blockWriter(func(b []byte) (int, error) { calls++; a.s.At = time.Now().Add(-time.Second); return len(b), nil }))
	if err == nil || calls != 1 || !strings.Contains(err.Error(), "stale") {
		t.Fatal(err, calls)
	}
}
func TestRoadAndPreviewGainCaps(t *testing.T) {
	for _, road := range []bool{false, true} {
		c := defaults()
		c.Gain = 35
		c.Road = road
		var synth liveSynth
		peak := 0
		now := time.Now()
		for i := 0; i < 20; i++ {
			now = now.Add(50 * time.Millisecond)
			b, _ := synth.block(c, speedSample{KPH: 70, Valid: true, At: now}, powerSample{}, now)
			for j := 0; j < len(b); j += 2 {
				q := int(int16(binary.LittleEndian.Uint16(b[j:])))
				if q < 0 {
					q = -q
				}
				if q > peak {
					peak = q
				}
			}
		}
		if (!road && peak > 3277) || (road && (peak <= 3277 || peak > 11469)) {
			t.Fatal(road, peak)
		}
	}
}
