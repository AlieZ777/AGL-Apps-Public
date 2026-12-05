package main

import (
	"context"
	"math"
	"testing"
	"time"
)

func Test080SmartShift(t *testing.T) {
	for _, g := range []int{6, 8} {
		c := defaults()
		o := smartOptions(c.roadOptions)
		d := studioLine(g, o)
		if adaptiveUp(d, 0, 0, 1) != 35 || adaptiveUp(d, 0, 3, 1) <= 35 {
			t.Fatal("adaptive threshold")
		}
		m := sportModel{dr: d, options: &o}
		now := time.Now()
		step := func(v float64) sportState {
			now = now.Add(75 * time.Millisecond)
			return m.step(speedSample{KPH: v, At: now, Valid: true}, powerSample{}, now, .1)
		}
		for i := 0; i < 30; i++ {
			step(125)
		}
		last := m.gear
		downs := 0
		for v := 125.; v >= 8; v -= 1.1 {
			d := step(v)
			if d.Shift == "down" {
				if d.Gear != last-1 {
					t.Fatal("skip gear", d)
				}
				last = d.Gear
				if d.Rapid {
					downs++
				}
			}
		}
		if downs < 3 {
			t.Fatal(g, downs)
		}
	}
}
func Test080SmartRegen(t *testing.T) {
	c := defaults()
	o := smartOptions(c.roadOptions)
	m := sportModel{dr: studioLine(8, o), options: &o}
	now := time.Now()
	step := func(v float64) sportState {
		now = now.Add(2 * time.Second)
		return m.step(speedSample{KPH: 52, At: now, Valid: true}, powerSample{Sample: Sample{Value: v, Unit: "kWhPerHour", Valid: true}, At: now}, now, .1)
	}
	if step(99).Pop {
		t.Fatal("positive")
	}
	d := step(-8)
	if !d.Pop || d.PopStrength >= .45 {
		t.Fatal("light", d)
	}
	d = step(-99)
	if !d.Pop || d.PopStrength != 1 {
		t.Fatal("strong", d)
	}
	if step(-99).Pop {
		t.Fatal("repeat")
	}
}
func Test080GainAndDuration(t *testing.T) {
	c := defaults()
	c.Gain = 20
	for _, speed := range []float64{0, 30, 70} {
		c.Boost = 0
		a := smartGain(c, speed, .7)
		c.Boost = 50
		if math.Abs(smartGain(c, speed, .7)-1.5*a) > 1e-9 {
			t.Fatal("boost")
		}
		c.Boost = -50
		if math.Abs(smartGain(c, speed, .7)-.5*a) > 1e-9 {
			t.Fatal("cut")
		}
	}
	c.Duration = 0
	if !validSettings(c) {
		t.Fatal("manual rejected")
	}
	ctx, cancel, deadline := roadSession(context.Background(), 0)
	if !deadline.IsZero() {
		t.Fatal("deadline")
	}
	cancel()
	<-ctx.Done()
	c.Boost = 51
	if validSettings(c) {
		t.Fatal("boost range")
	}
}
