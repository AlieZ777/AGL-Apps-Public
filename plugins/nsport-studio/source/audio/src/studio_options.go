package main

import (
	"math"
	"time"
)

// All values are virtual sound parameters; regen is the signed kWh/h display,
// numerically equivalent to kW, not a measurement of motor shaft power.
type roadOptions struct {
	Duration      int             `json:"duration"`
	GainLimit     int             `json:"gainlimit"`
	RegenStart    int             `json:"regenstart"`
	RegenStrong   int             `json:"regenstrong"`
	PopCount      int             `json:"popcount"`
	PopTime       int             `json:"poptime"` // tenths of a second
	PopChance     int             `json:"popchance"`
	PopRandom     int             `json:"poprandom"`
	PopDepth      int             `json:"popdepth"`
	PopCooldown   int             `json:"popcooldown"` // tenths of a second
	PopMinSpeed   int             `json:"popminspeed"`
	PopMinRPM     int             `json:"popminrpm"`
	FirstShift    int             `json:"firstshift"`
	ShiftSpread   int             `json:"shiftspread"`
	DownHyst      int             `json:"downhyst"`
	UpInterval    int             `json:"upinterval"`
	RapidInterval int             `json:"rapidinterval"`
	DownBlip      int             `json:"downblip"`
	BufferMS      int             `json:"bufferms"`
	Style         int             `json:"style"`
	Boost         int             `json:"boost"`
	Ignition      ignitionOptions `json:"ignition"`
	smart         bool
}

func defaultRoadOptions() roadOptions {
	return roadOptions{180, 35, 20, 80, 10, 24, 100, 100, 100, 20, 8, 1000, 35, 100, 9, 850, 280, 100, 160, 1, 0, defaultIgnition(), false}
}
func (o roadOptions) valid() bool {
	return o.Ignition.valid() && (o.Duration == 0 || o.Duration >= 30 && o.Duration <= 600) && o.Style >= 0 && o.Style <= 2 && o.Boost >= -50 && o.Boost <= 50 && o.GainLimit >= 5 && o.GainLimit <= 70 && o.RegenStart >= 1 && o.RegenStart <= 99 && o.RegenStrong >= 1 && o.RegenStrong <= 99 && o.PopCount >= 1 && o.PopCount <= 20 && o.PopTime >= 2 && o.PopTime <= 50 && o.PopChance >= 0 && o.PopChance <= 100 && o.PopRandom >= 0 && o.PopRandom <= 100 && o.PopDepth >= 50 && o.PopDepth <= 200 && o.PopCooldown >= 5 && o.PopCooldown <= 100 && o.PopMinSpeed >= 0 && o.PopMinSpeed <= 60 && o.PopMinRPM >= 650 && o.PopMinRPM <= 5000 && o.FirstShift >= 35 && o.FirstShift <= 45 && o.ShiftSpread >= 90 && o.ShiftSpread <= 115 && o.DownHyst >= 4 && o.DownHyst <= 15 && o.UpInterval >= 500 && o.UpInterval <= 1500 && o.RapidInterval >= 200 && o.RapidInterval <= 600 && o.DownBlip >= 50 && o.DownBlip <= 150 && (o.BufferMS == 160 || o.BufferMS == 220 || o.BufferMS == 300)
}
func studioLine(gears int, o roadOptions) driveline {
	d := drivelineFor(gears)
	d.Up = append([]float64(nil), d.Up...)
	d.Up[0] = float64(o.FirstShift)
	for i := 1; i < len(d.Up); i++ {
		d.Up[i] = math.Max(d.Up[i-1]+8, d.Up[i]*float64(o.ShiftSpread)/100)
	}
	return d
}

func (m *sportModel) regenStep(d *sportState, s speedSample, p powerSample, now time.Time) {
	o := m.options
	strong := math.Max(float64(o.RegenStrong), float64(o.RegenStart))
	d.RegenValid = d.PowerValid && p.Unit == "kWhPerHour" && math.Abs(p.Value) <= 100
	if d.RegenValid {
		d.Regen = clamp(-p.Value, 0, 99)
	}
	if !d.RegenValid || s.KPH < float64(o.PopMinSpeed) || s.KPH < 1 || m.accel > .20 {
		m.regenTier = 0
		m.coast = false
		d.Coast = false
		return
	}
	// A fresh positive acceleration observation vetoes stale negative consumption.
	// No speculative pop when the consumption sign is unknown.
	if p.Value > 0.5 {
		m.regenTier = 0
		m.coast = false
		return
	}
	if p.Value <= -1 {
		m.coast = true
	} else if p.Value >= -.3 {
		m.coast = false
	}
	d.Coast = m.coast
	if d.RPM < float64(o.PopMinRPM) {
		m.regenTier = 0
		return
	}
	tier := 0
	if d.Regen >= float64(o.RegenStart) {
		tier = 1
	}
	if d.Regen >= strong {
		tier = 2
	}
	// 3 kW hysteresis on falling crossings; trigger once per rise or strong crossing.
	if m.regenTier == 2 && d.Regen > 0 && d.Regen >= strong-3 {
		tier = 2
	}
	if m.regenTier == 1 && d.Regen >= math.Max(0, float64(o.RegenStart)-3) && d.Regen > 0 {
		if tier < 1 {
			tier = 1
		}
	}
	if p.At.After(m.powerAt) {
		m.powerAt = p.At
		if tier > m.regenTier && now.Sub(m.lastPop) >= time.Duration(o.PopCooldown)*100*time.Millisecond {
			d.Pop = true
			m.lastPop = now
			d.PopStrength = .35 + .65*d.Regen/99
			if tier == 2 {
				d.PopStrength = 1
			}
			m.regenTier = tier
		} else if tier < m.regenTier {
			m.regenTier = tier
		}
	}
}
func (e *sportVoice) regenBurst(d sportState) {
	o := d.policy
	if o.PopChance == 0 || (o.PopChance < 100 && e.random()*100 >= float64(o.PopChance)) {
		return
	}
	e.pulses = [20]exhaustPulse{}
	variation := float64(o.PopRandom) / 100
	strength := clamp(d.PopStrength, .1, 1)
	count := int(math.Round(float64(o.PopCount) * (.4 + .6*strength)))
	count += int(math.Round((e.random()*2 - 1) * variation * 2))
	e.count = int(clamp(float64(count), 1, float64(o.PopCount)))
	span := clamp(float64(o.PopTime)/10*pct(e.mix.Tail), .2, 5)
	if o.smart {
		span = clamp(span*(.35+.65*strength), .2, 5)
		if strength < .45 {
			e.count = int(clamp(float64(e.count), 1, 3))
		}
	}
	e.burstDuration = span
	e.regenPopScale = .50 + .50*strength
	on := 0.
	for j := 0; j < e.count; j++ {
		if j > 0 {
			on += span * .72 / float64(e.count) * (.65 + .7*(.5+(e.random()-.5)*variation))
		}
		hz := clamp((57+(e.random()-.5)*26*variation)*100/float64(o.PopDepth), 35, 110)
		e.pulses[j] = exhaustPulse{on: on, weight: (.7 + .3*strength) * (.9 + (e.random()-.5)*.2*variation), hz: hz, decay: .06 + .03*variation*e.random(), tail: math.Min(.24, span*.25)}
		e.pulseKind[j] = int(e.random() * 4 * variation)
	}
	e.popTime = span
}
