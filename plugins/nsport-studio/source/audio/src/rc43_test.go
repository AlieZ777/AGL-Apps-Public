package main

import (
	"bytes"
	"math"
	"testing"
	"time"
)

func TestRC43(t *testing.T) {
	a, b := dieselDemo(.25), dieselDemo(.35)
	if len(b) != 12*rate*4 || math.Abs(rmsPCM(b)/rmsPCM(a)-1.4) > .01 {
		t.Fatal(len(b), rmsPCM(b)/rmsPCM(a))
	}
	t.Logf("RMS .25=%.1f .35=%.1f ratio=%.3f", rmsPCM(a), rmsPCM(b), rmsPCM(b)/rmsPCM(a))
	e := newDiesel()
	e.block(2000, .35, true)
	if e.rpm < 1800 {
		t.Fatal(e.rpm)
	}
	t.Logf("50ms RPM response: %.1f", e.rpm)
	if !bytes.Equal(e.block(0, 0, false), make([]byte, dieselFrames*4)) {
		t.Fatal("mute")
	}
	n := time.Now()
	s := speedSample{KPH: 35, Valid: true, At: n}
	p := powerSample{Sample: Sample{Value: 60, Unit: "kWhPer100Km", Valid: true}, At: n}
	d := dieselModel(s, p, n, .35)
	if !d.Valid || d.PowerKW != 21 || d.Gain <= .25 || d.Gain > .35 {
		t.Fatal(d)
	}
	if dieselModel(s, p, n.Add(3*dualInterval+time.Millisecond), .35).Valid {
		t.Fatal("stale")
	}
}
