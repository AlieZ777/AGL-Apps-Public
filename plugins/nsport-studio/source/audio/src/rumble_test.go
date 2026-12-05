package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestRumbleVariation(t *testing.T) {
	e := newSportVoice()
	e.rng = 1234567
	seen := map[[20]exhaustPulse]bool{}
	counts := map[int]bool{}
	for i := 0; i < 100; i++ {
		e.newBurst()
		counts[e.count] = true
		if seen[e.pulses] {
			t.Fatal("duplicate cluster")
		}
		seen[e.pulses] = true
		for j := 0; j < e.count; j++ {
			p := e.pulses[j]
			if p.hz < 44 || p.hz > 70 || p.on+p.tail > popDuration {
				t.Fatal(p)
			}
		}
	}
	if len(counts) != 5 {
		t.Fatal(counts)
	}
	t.Logf("100 distinct normal pulse clusters; counts %v", counts)
}
func TestRumbleMuteAndCancel(t *testing.T) {
	e := newSportVoice()
	d := sportState{speedOnlyState: speedOnlyState{Valid: true, RPM: 2000, Gain: .35}, Coast: true, Pop: true}
	e.block(d)
	d.Pop = false
	d.Coast = false
	e.block(d)
	if e.popTime != 0 {
		t.Fatal("burst continued")
	}
	d.Valid = false
	if !bytes.Equal(e.block(d), make([]byte, dieselFrames*4)) {
		t.Fatal("invalid speed audible")
	}
	d.Valid = true
	d.Gain = 0
	d.Pop = true
	d.Coast = true
	b := e.block(d)
	for i := 0; i < len(b); i += 2 {
		if math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:])))) > 0 {
			t.Fatal("zero gain not silent")
		}
	}
}
