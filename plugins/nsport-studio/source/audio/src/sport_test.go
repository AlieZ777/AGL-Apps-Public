package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestSportModel(t *testing.T) {
	start := time.Now()
	m := sportModel{}
	ref := sportModel{}
	ups, downs, pops := 0, 0, 0
	for i := 0; i < 180; i++ {
		n := start.Add(time.Duration(i) * 150 * time.Millisecond)
		v := 0.
		kw := 0.
		switch {
		case i < 80:
			v = float64(i)
			kw = 20
		case i < 100:
			v = 80
			kw = 20
		default:
			v = math.Max(0, 80-float64(i-100))
			kw = -7
		}
		s := speedSample{KPH: v, At: n, Valid: true}
		p := powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: n}
		a := m.step(s, p, n, .35)
		b := ref.step(s, powerSample{}, n, .35)
		if a.RPM != b.RPM || a.Gear != b.Gear || a.Gain != b.Gain || a.Valid != b.Valid || a.Shift != b.Shift {
			t.Fatal("power influenced base speed model", a, b)
		}
		switch a.Shift {
		case "up":
			ups++
		case "down":
			downs++
		}
		if a.Pop {
			pops++
			if !a.Coast {
				t.Fatal("pop without coast")
			}
		}
		if a.Gear < 1 || a.Gear > 6 {
			t.Fatal(a)
		}
	}
	if ups < 3 || downs < 3 || pops != 1 {
		t.Fatal(ups, downs, pops)
	}
	t.Logf("%d upshifts, %d downshifts, %d coast backfire; identical speed model with missing power", ups, downs, pops)
}
func TestSportStale(t *testing.T) {
	n := time.Now()
	m := sportModel{}
	s := speedSample{KPH: 20, At: n, Valid: true}
	p := powerSample{Sample: Sample{Value: 10, Unit: "kWhPerHour", Valid: true}, At: n}
	m.step(s, p, n, .35)
	d := m.step(speedSample{KPH: 20, At: n.Add(2 * time.Second), Valid: true}, p, n.Add(2*time.Second), .35)
	if !d.Valid || d.PowerValid || d.Coast || d.Pop {
		t.Fatal(d)
	}
	d = m.step(s, p, n.Add(2*time.Second), .35)
	if d.Valid {
		t.Fatal(d)
	}
	e := newSportVoice()
	if !bytes.Equal(e.block(d), make([]byte, dieselFrames*4)) {
		t.Fatal("stale not muted")
	}
}
func TestSportPCM(t *testing.T) {
	b := sportDemo(.35)
	if len(b) != 16*rate*4 {
		t.Fatal(len(b))
	}
	peak := 0.
	sum := 0.
	for i := 0; i < len(b); i += 4 {
		l := int16(binary.LittleEndian.Uint16(b[i:]))
		r := int16(binary.LittleEndian.Uint16(b[i+2:]))
		if l != r {
			t.Fatal("stereo mismatch")
		}
		x := float64(l) / 32767
		peak = math.Max(peak, math.Abs(x))
		sum += x * x
	}
	if peak > .35 || peak < .1 {
		t.Fatal(peak)
	}
	t.Logf("peak %.4f, RMS %.4f, 16 seconds PCM", peak, math.Sqrt(sum/float64(len(b)/4)))
}
