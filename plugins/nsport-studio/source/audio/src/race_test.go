package main

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestRaceSequentialDownshift(t *testing.T) {
	m, ref := sportModel{}, sportModel{}
	start := time.Now()
	lastGear := 0
	lastDown := time.Time{}
	downs := 0
	fast := 0
	long := 0
	voice := newSportVoice()
	for i := 0; i < 44; i++ {
		now := start.Add(time.Duration(i) * 150 * time.Millisecond)
		v := 140.
		kw := 20.
		if i >= 6 {
			v = math.Max(0, 140-float64(i-5)*5)
			kw = -10
		}
		s := speedSample{KPH: v, At: now, Valid: true}
		p := powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: now}
		d := m.step(s, p, now, .35)
		b := ref.step(s, powerSample{}, now, .35)
		if d.Gear != b.Gear || d.RPM != b.RPM || d.Shift != b.Shift || d.Rapid != b.Rapid {
			t.Fatal("power influenced gear", d, b)
		}
		if d.Shift == "down" {
			downs++
			if lastGear-d.Gear != 1 {
				t.Fatal("skipped gear", d)
			}
			if !lastDown.IsZero() && now.Sub(lastDown) < 850*time.Millisecond {
				fast++
			}
			lastDown = now
			t.Logf("down %d -> %d at %.1f km/h, %.2f m/s2", lastGear, d.Gear, v, d.Accel)
		}
		if d.Pop {
			voice.block(d)
			if d.Rapid && voice.burstDuration == popDuration {
				long++
			}
		}
		lastGear = d.Gear
	}
	if downs < 4 || fast < 1 || long != 1 {
		t.Fatal(downs, fast, long)
	}
}
func TestRaceLongBurst(t *testing.T) {
	e := newSportVoice()
	e.rng = 932
	seen := map[[20]exhaustPulse]bool{}
	for i := 0; i < 100; i++ {
		e.burst(true)
		if seen[e.pulses] || e.count < 8 || e.count > 12 {
			t.Fatal("burst range/duplicate")
		}
		seen[e.pulses] = true
		for j := 0; j < e.count; j++ {
			p := e.pulses[j]
			if p.on+p.tail > popDuration || p.hz < 44 || p.hz > 70 {
				t.Fatal(p)
			}
		}
	}
	d := sportState{speedOnlyState: speedOnlyState{Valid: true, RPM: 2400, Gain: .35}, Coast: true, Pop: true, Rapid: true}
	peak := 0.
	for i := 0; i < 48; i++ {
		b := e.block(d)
		d.Pop = false
		for j := 0; j < len(b); j += 2 {
			peak = math.Max(peak, math.Abs(float64(int16(binary.LittleEndian.Uint16(b[j:]))))/32767)
		}
	}
	if peak > .35 || peak < .2 {
		t.Fatal(peak)
	}
	d.Coast = false
	e.block(d)
	if e.popTime != 0 {
		t.Fatal("not canceled")
	}
	t.Logf("100 distinct long bursts, max PCM %.4f; cancellation verified", peak)
}
