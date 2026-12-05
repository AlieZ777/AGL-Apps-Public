package main

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestDeepFirstGear(t *testing.T) {
	m := sportModel{}
	n := time.Now()
	for i := 0; i < 34; i++ {
		a := n.Add(time.Duration(i) * 150 * time.Millisecond)
		d := m.step(speedSample{KPH: float64(i), At: a, Valid: true}, powerSample{}, a, .35)
		if d.Gear != 1 || d.Shift != "" {
			t.Fatal(d)
		}
	}
	a := n.Add(34 * 150 * time.Millisecond)
	d := m.step(speedSample{KPH: 34, At: a, Valid: true}, powerSample{}, a, .35)
	if d.Gear != 2 || d.Shift != "up" {
		t.Fatal(d)
	}
}
func TestDeepPopContrast(t *testing.T) {
	e := newSportVoice()
	d := sportState{speedOnlyState: speedOnlyState{Valid: true, RPM: 1800, Gain: .35}, Coast: true}
	for i := 0; i < 10; i++ {
		e.block(d)
	}
	base := e.block(d)
	d.Pop = true
	var burst []byte
	for i := 0; i < 48; i++ {
		burst = append(burst, e.block(d)...)
		d.Pop = false
	}
	peak := func(b []byte) float64 {
		p := 0.
		for i := 0; i < len(b); i += 4 {
			p = math.Max(p, math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:])))/32767))
		}
		return p
	}
	basePeak := peak(base)
	for j := 0; j < e.count; j++ {
		on := e.pulses[j].on
		start := int(on*rate) * 4
		end := start + 1984*4
		p := peak(burst[start:end])
		if p < basePeak*1.6 || p > .35 {
			t.Fatal(on, p, basePeak)
		}
		t.Logf("pulse %.2fs peak %.3f vs coast %.3f", on, p, basePeak)
	}
	d.Coast = false
	e.block(d)
	if e.popTime != 0 {
		t.Fatal("coast cancellation")
	}
}
