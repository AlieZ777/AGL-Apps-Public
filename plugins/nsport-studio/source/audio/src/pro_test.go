package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestProDemo(t *testing.T) {
	b := proDemo(.35)
	if len(b) != 30*rate*4 {
		t.Fatal(len(b))
	}
	p, s := 0., 0.
	for i := 0; i < len(b); i += 4 {
		x := float64(int16(binary.LittleEndian.Uint16(b[i:]))) / 32767
		p = math.Max(p, math.Abs(x))
		s += x * x
	}
	if p > .35 || p < .15 {
		t.Fatal(p)
	}
	if !bytes.Equal(b[len(b)-rate*4:], make([]byte, rate*4)) {
		t.Fatal("shutdown tail not silent")
	}
	t.Logf("30s preview, peak %.5f RMS %.5f", p, math.Sqrt(s/float64(len(b)/4)))
}
func TestProLayers(t *testing.T) {
	e := newSportVoice()
	d := sportState{speedOnlyState: speedOnlyState{Valid: true, SpeedKPH: 75, RPM: 3300, Gain: .35}, Accel: 2.8, Gear: 3}
	for i := 0; i < 15; i++ {
		e.block(d)
	}
	if e.turbo < .2 || e.valve < .4 || e.gearPhase == 0 {
		t.Fatal("layers inactive")
	}
	d.Coast = true
	d.Pop = true
	e.block(d)
	if e.release <= 0 || e.popTime <= 0 {
		t.Fatal("coast layers inactive")
	}
	d.Coast = false
	d.Pop = false
	e.block(d)
	if e.release != 0 || e.popTime != 0 {
		t.Fatal("coast not canceled")
	}
	d.Valid = false
	if !bytes.Equal(e.block(d), make([]byte, dieselFrames*4)) {
		t.Fatal("invalid not mute")
	}
	seen := map[int]bool{}
	for i := 0; i < 100; i++ {
		e.burst(true)
		for j := 0; j < e.count; j++ {
			seen[e.pulseKind[j]] = true
		}
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
}
