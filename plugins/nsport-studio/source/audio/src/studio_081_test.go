package main

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func lifecycleEnergy(b []byte) (peak int, rms float64) {
	for i := 0; i < len(b); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(b[i:])))
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
		rms += float64(v * v)
	}
	return peak, math.Sqrt(rms/float64(len(b)/2)) / 32768
}
func Test081LifecycleAudio(t *testing.T) {
	for p := range presets {
		c := defaults()
		c.Road = true
		c.Preset = p
		c.Gain = 25
		c.GainLimit = 35
		var s liveSynth
		now := time.Now()
		var out []byte
		var startEnergy, idleEnergy float64
		render := func(event string) []byte {
			now = now.Add(50 * time.Millisecond)
			b, _ := s.blockEvent(c, speedSample{KPH: 0, At: now, Valid: true}, powerSample{}, now, event)
			peak, _ := lifecycleEnergy(b)
			if peak > 11469 {
				t.Fatal("peak", peak)
			}
			out = append(out, b...)
			return b
		}
		for i := 0; i < 90; i++ {
			ev := ""
			if i == 0 {
				ev = "road-start"
			}
			b := render(ev)
			_, r := lifecycleEnergy(b)
			if i >= 29 && i < 43 {
				startEnergy += r
			}
			if i >= 72 && i < 86 {
				idleEnergy += r
			}
		}
		if startEnergy <= idleEnergy*1.10 {
			t.Fatal("start not distinct", presets[p], startEnergy, idleEnergy)
		}
		if s.voice.roadStart > 1e-6 {
			t.Fatal("startup still active")
		}
		for i := 0; i < 40; i++ {
			now = now.Add(50 * time.Millisecond)
			b, _ := s.block(c, speedSample{KPH: float64(i), At: now, Valid: true}, powerSample{}, now)
			out = append(out, b...)
		}
		for i := 0; i < 25; i++ {
			now = now.Add(50 * time.Millisecond)
			b, _ := s.block(c, speedSample{KPH: 0, At: now, Valid: true}, powerSample{}, now)
			out = append(out, b...)
		}
		for i := 0; i < 30; i++ {
			ev := ""
			if i == 0 {
				ev = "road-stop"
			}
			b := render(ev)
			if i == 30-1 && binary.LittleEndian.Uint32(b[len(b)-4:]) != 0 {
				t.Fatal("tail final sample not silent")
			}
		}
		if p == 4 || p == 0 {
			if dir := os.Getenv("NSPORT_RENDER_DIR"); dir != "" {
				if err := writeWav(filepath.Join(dir, "nsport-081-"+presets[p]+".wav"), out); err != nil {
					t.Fatal(err)
				}
			}
		}
		t.Logf("%s startup/idle RMS ratio %.2f; tail %.2fs, final sample zero", presets[p], startEnergy/idleEnergy, 1.5)
	}
}
func Test081ParkedOffTail(t *testing.T) {
	c := defaults()
	c.Road = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "road", active: true, road: true, cancel: cancel, s: speedSample{Valid: true, At: time.Now()}}
	calls := 0
	var final []byte
	err := a.roadPCM(ctx, blockWriter(func(b []byte) (int, error) {
		calls++
		final = b
		a.mu.Lock()
		a.s.At = time.Now()
		a.mu.Unlock()
		if calls == 40 {
			c.Road = false
			a.configure(c, true)
			if ctx.Err() != nil || !a.roadEnding {
				t.Fatal("no graceful stop")
			}
		}
		return len(b), nil
	}))
	if err != nil || calls != 40+30 || binary.LittleEndian.Uint32(final[len(final)-4:]) != 0 {
		t.Fatal(err, calls)
	}
}
func Test081TailMovementCancels(t *testing.T) {
	c := defaults()
	c.Road = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "road", active: true, road: true, cancel: cancel, s: speedSample{Valid: true, At: time.Now()}}
	calls := 0
	err := a.roadPCM(ctx, blockWriter(func(b []byte) (int, error) {
		calls++
		a.s.At = time.Now()
		if calls == 2 {
			c.Road = false
			a.configure(c, true)
		}
		if calls == 3 {
			a.s.KPH = 2
		}
		return len(b), nil
	}))
	if err == nil || calls != 3 {
		t.Fatal(err, calls)
	}
}
func Test081HardStopNoTail(t *testing.T) {
	c := defaults()
	c.Road = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &studio{ctx: ctx, cfg: c, playingCfg: c, configOK: true, phase: "road", active: true, road: true, cancel: cancel, s: speedSample{Valid: true, At: time.Now()}}
	a.stop("Manual stop")
	c.Road = false
	a.configure(c, true)
	if ctx.Err() == nil || a.roadEnding {
		t.Fatal("hard stop unexpectedly played tail")
	}
}
