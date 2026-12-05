package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestV6(t *testing.T) {
	e := newV6()
	b := e.block(2000, .35, true)
	if len(b) != dieselFrames*4 || e.rpm < 1800 {
		t.Fatal(len(b), e.rpm)
	}
	if !bytes.Equal(e.block(0, 0, false), make([]byte, dieselFrames*4)) {
		t.Fatal("mute")
	}
	e = newV6()
	for i := 0; i < 40; i++ {
		b = e.block(1200, .35, true)
	}
	for i := 0; i < len(b); i += 4 {
		l := int16(binary.LittleEndian.Uint16(b[i:]))
		r := int16(binary.LittleEndian.Uint16(b[i+2:]))
		if l != r || math.Abs(float64(l)) > .35*32767 {
			t.Fatal("peak or channel")
		}
	}
	power := func(f float64) float64 {
		var a, c float64
		for i := 0; i < dieselFrames; i++ {
			x := float64(int16(binary.LittleEndian.Uint16(b[4*i:])))
			p := 2 * math.Pi * f * float64(i) / rate
			a += x * math.Cos(p)
			c += x * math.Sin(p)
		}
		return a*a + c*c
	}
	if power(60) < power(120) || power(60) < power(20) {
		t.Fatal("firing order")
	}
	if len(v6Demo(.35)) != 12*rate*4 {
		t.Fatal("demo duration")
	}
	t.Log("V6 firing order, gain, 50ms blocks, mute verified")
}
