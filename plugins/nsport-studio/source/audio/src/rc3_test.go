package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func rmsPCM(b []byte) float64 {
	var sum float64
	for i := 0; i+1 < len(b); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(b[i : i+2])))
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(b)/2))
}
func TestRC3Gain(t *testing.T) {
	now := time.Now()
	s := speedSample{KPH: 31.7, Valid: true, At: now}
	p := powerSample{Sample: Sample{Value: 91.5, Unit: "kWhPer100Km", Valid: true}, At: now}
	a, b := model(s, p, now, .05), model(s, p, now, .25)
	if !a.Valid || !b.Valid || math.Abs(b.Gain/a.Gain-5) > 1e-9 || a.RPM != b.RPM {
		t.Fatal(a, b)
	}
	ea, err := load("../sounds", .05)
	if err != nil {
		t.Fatal(err)
	}
	eb, err := load("../sounds", .25)
	if err != nil {
		t.Fatal(err)
	}
	var x, y []byte
	for i := 0; i < 20; i++ {
		x = ea.targetBlock(a.RPM, a.Gain, true)
		y = eb.targetBlock(b.RPM, b.Gain, true)
	}
	ratio := rmsPCM(y) / rmsPCM(x)
	if ratio < 4.95 || ratio > 5.05 {
		t.Fatal(ratio)
	}
	t.Logf("Representative 31.7 km/h, 29.0 kW: PCM RMS ratio %.4f, gain %.4f -> %.4f", ratio, a.Gain, b.Gain)
	if !bytes.Equal(eb.targetBlock(0, 0, false), make([]byte, chunk*4)) {
		t.Fatal("mute failed")
	}
}
