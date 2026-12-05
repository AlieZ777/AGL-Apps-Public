package main

import (
	"math"
	"time"
)

// Entirely fictional scenario for stationary/offline listening. No vehicle input.
func proDemo(gain float64) []byte { return proDemoWith(gain, newSportVoice()) }

// proDemoWith renders the same scenario through a caller-supplied voice, using
// the driveline implied by that voice's preset.
func proDemoWith(gain float64, e *sportVoice) []byte {
	return proDemoOn(gain, e, drivelineFor(e.tb.gears()))
}

// proDemoOn is proDemoWith with an explicit driveline, so a four-cylinder
// eight-speed preset can be rendered with the same scripted scenario.
func proDemoOn(gain float64, e *sportVoice, dl driveline) []byte {
	m := sportModel{dr: dl}
	start := time.Now()
	var out []byte
	for i := 0; i < 600; i++ {
		t := float64(i) / 20
		v, kw := 0., 0.
		switch {
		case t < 3:
		case t < 13:
			v = (t - 3) * 14
			kw = 22
		case t < 14:
			v = 140
			kw = 16
		case t < 19:
			v = math.Max(10, 140-(t-14)*26)
			kw = -12
		case t < 23:
			v = 10 + (t-19)*10
			kw = 16
		case t < 24:
			v = 50
			kw = 12
		case t < 27:
			v = math.Max(0, 50-(t-24)*18)
			kw = -6
		}
		now := start.Add(time.Duration(i) * 50 * time.Millisecond)
		d := m.step(speedSample{KPH: v, Valid: true, At: now}, powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: now}, now, gain)
		if i == 0 {
			d.DemoEvent = "start"
		}
		if i == 550 {
			d.DemoEvent = "stop"
		}
		if i >= 574 {
			d.Valid = false
		}
		out = append(out, e.block(d)...)
	}
	return out
}
