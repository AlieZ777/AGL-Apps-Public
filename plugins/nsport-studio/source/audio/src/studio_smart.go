package main

import (
	"context"
	"math"
	"time"
)

// Simplified driving styles: comfort, sport, race. No actual pedal signal.
func smartOptions(o roadOptions) roadOptions {
	d := defaultRoadOptions()
	d.Duration = o.Duration
	d.GainLimit = o.GainLimit
	d.Style = o.Style
	d.Boost = o.Boost
	d.Ignition = o.Ignition
	d.BufferMS = o.BufferMS
	d.smart = true
	d.RapidInterval = 220
	d.DownBlip = 135
	d.PopCooldown = 15
	switch o.Style {
	case 0:
		d.RegenStart = 30
		d.RegenStrong = 85
		d.PopCount = 5
		d.PopTime = 14
		d.PopChance = 75
	case 2:
		d.RegenStart = 12
		d.RegenStrong = 65
		d.PopCount = 14
		d.PopTime = 30
		d.RapidInterval = 200
	default:
		d.RegenStart = 20
		d.RegenStrong = 80
		d.PopCount = 10
		d.PopTime = 24
	}
	return d
}
func adaptiveUp(d driveline, i int, accel float64, style int) float64 {
	// Acceleration magnitude is only a proxy for pedal/load, not a measurement.
	extra := clamp((accel-.35)/2.5, 0, 1) * float64(5+style*2)
	base := d.Up[i]
	if i == 0 {
		base = 35
	}
	return math.Min(base+extra, base+12)
}
func smartGain(c settings, speed, cap float64) float64 {
	// One shared, smoothly changing speed envelope for all sound layers.
	v := clamp(speed/70, 0, 1)
	curve := .50 + .50*v*v*(3-2*v)
	return clamp(float64(c.Gain)/100*(1+float64(c.Boost)/100)*curve, 0, cap)
}
func roadSession(parent context.Context, seconds int) (context.Context, context.CancelFunc, time.Time) {
	if seconds == 0 {
		c, cancel := context.WithCancel(parent)
		return c, cancel, time.Time{}
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	c, cancel := context.WithDeadline(parent, deadline)
	return c, cancel, deadline
}
func (m *sportModel) smartRegen(d *sportState, s speedSample, p powerSample, now time.Time) {
	o := m.options
	d.RegenValid = d.PowerValid && p.Unit == "kWhPerHour" && math.Abs(p.Value) <= 100
	if d.RegenValid {
		d.Regen = clamp(-p.Value, 0, 99)
	}
	if !d.RegenValid || s.KPH < 8 || m.accel > .35 || p.Value > 0.5 {
		m.regenTier = 0
		m.coast = false
		d.Coast = false
		return
	}
	m.coast = p.Value <= -.5
	d.Coast = m.coast
	if !m.coast {
		m.regenTier = 0
		return
	}
	// Light lift at high virtual RPM, strong regen, or rapid deceleration with confirmed regen.
	high := d.RPM >= m.line().Idle+.48*(m.line().MaxRPM-m.line().Idle)
	tier := 0
	if high && d.Regen >= 5 && m.accel < .15 {
		tier = 1
	}
	if d.Regen >= float64(o.RegenStart) {
		tier = 2
	}
	if d.Regen >= float64(o.RegenStrong) || d.Rapid && d.Regen >= float64(o.RegenStart) {
		tier = 3
	}
	if tier < m.regenTier && d.Regen > 0 { // hysteresis near falling threshold
		threshold := 5.
		if m.regenTier == 2 {
			threshold = float64(o.RegenStart)
		}
		if m.regenTier == 3 {
			threshold = float64(o.RegenStrong)
		}
		if d.Regen >= threshold-3 {
			tier = m.regenTier
		}
	}
	if tier > m.regenTier && now.Sub(m.lastPop) >= time.Duration(o.PopCooldown)*100*time.Millisecond {
		d.Pop = true
		m.lastPop = now
		m.regenTier = tier
		d.PopStrength = .25 + .65*d.Regen/99
		if tier == 3 {
			d.PopStrength = 1
		}
	} else if tier < m.regenTier {
		m.regenTier = tier
	}
}
