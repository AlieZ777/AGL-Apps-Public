package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"
)

// Preview scenario only. No vehicle control or measured pedal is implied.
func parkedScenario(i int, now time.Time) (speedSample, powerSample, string) {
	t := float64(i) / 20
	v, kw := 0., 0.
	switch {
	case t < 4:
	case t < 13:
		v, kw = (t-4)*140/9, 22
	case t < 14:
		v, kw = 140, 16
	case t < 19:
		v, kw = math.Max(10, 140-(t-14)*26), -99
	case t < 23:
		v, kw = 10+(t-19)*10, 16
	case t < 24:
		v, kw = 50, 12
	case t < 27:
		v, kw = math.Max(0, 50-(t-24)*18), -45
	}
	event := ""
	if i == 0 {
		event = "road-start"
	}
	if i == 550 {
		event = "road-stop"
	}
	return speedSample{KPH: v, At: now, Valid: i < 600}, powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: now}, event
}

// Bounded streaming preview: use current tuning each block, never pre-render
// the whole scenario. Actual vehicle speed is checked before every PCM write.
// aplay backpressure paces the writer; the existing controller also cancels on
// movement/data loss, including when a pipe write is blocked.
func (a *studio) parkedInteractive(ctx context.Context, w io.Writer) error {
	var synth liveSynth
	start := time.Now()
	var peak, count int
	var energy float64
	defer func() {
		rms := 0.
		if count > 0 {
			rms = math.Sqrt(energy/float64(count)) / 32768
		}
		fmt.Printf("N-SPORT parked PCM: samples=%d peak=%.5f rms=%.5f (not measured loudness)\n", count, float64(peak)/32768, rms)
	}()
	for i := 0; i < 600; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.Lock()
		c, safe := a.playingCfg, a.configOK && stationary(a.s, time.Now()) && !a.cfg.Live && !a.cfg.Road
		a.mu.Unlock()
		if !safe || !validSettings(c) {
			return fmt.Errorf("parked preview stopped: moving, invalid data or config")
		}
		now := start.Add(time.Duration(i) * 50 * time.Millisecond)
		v, p, event := parkedScenario(i, now)
		c.Road = false
		b, d := synth.blockEvent(c, v, p, now, event)
		// Recheck right before feeding the player.
		a.mu.Lock()
		safe = a.configOK && stationary(a.s, time.Now()) && !a.cfg.Live && !a.cfg.Road
		a.liveData = d // Only synthetic audio telemetry is exposed; never simulated vehicle speed.
		a.mu.Unlock()
		if !safe {
			return fmt.Errorf("parked preview stopped: safety gate changed")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n != len(b) {
			return io.ErrShortWrite
		}
		for j := 0; j < n; j += 2 {
			q := int(int16(binary.LittleEndian.Uint16(b[j:])))
			if q < 0 {
				q = -q
			}
			if q > peak {
				peak = q
			}
			energy += float64(q * q)
			count++
		}
	}
	return nil
}
