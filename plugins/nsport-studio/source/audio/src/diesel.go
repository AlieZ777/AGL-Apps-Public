package main

import (
	"encoding/binary"
	"math"
	"time"
)

const dieselFrames = rate / 20 // 50 ms; retain validated ALSA buffer settings
const dieselMaxGain = .35
const dieselIdle = 650.0

// A four-stroke single cylinder has one combustion event every two rotations.
// Continuous phase, damped combustion pulse, piston/valve clatter and filtered noise.
// This is original procedural synthesis, not a recording of a real tractor.
type Diesel struct {
	phase, rpm, amp, dc, low, noiseLP float64
	rng                               uint32
}

func newDiesel() *Diesel { return &Diesel{rpm: dieselIdle, rng: 0x4d595df4} }
func (e *Diesel) block(rpm, gain float64, valid bool) []byte {
	b := make([]byte, dieselFrames*4)
	if !valid || math.IsNaN(rpm) || math.IsNaN(gain) || math.IsInf(rpm, 0) || math.IsInf(gain, 0) {
		*e = *newDiesel()
		return b
	}
	rpm = clamp(rpm, dieselIdle, 2200)
	gain = clamp(gain, 0, dieselMaxGain)
	for i := 0; i < dieselFrames; i++ {
		// RPM attack 25 ms, release 90 ms, amplitude ramp 20 ms.
		tau := .025
		if rpm < e.rpm {
			tau = .09
		}
		e.rpm += (rpm - e.rpm) / (rate * tau)
		e.amp += (gain - e.amp) / (rate * .020)
		f := e.rpm / 120
		e.phase += f / rate
		if e.phase >= 1 {
			e.phase -= 1
		}
		t := e.phase / f // seconds since firing
		// Low-frequency exhaust thump and resonant metallic cylinder knock.
		exhaust := math.Exp(-t*45) * (1 - math.Exp(-t*1100)) * (.62*math.Sin(2*math.Pi*72*t) + .30*math.Sin(2*math.Pi*137*t))
		knock := .32*math.Exp(-t*175)*math.Sin(2*math.Pi*390*t) + .13*math.Exp(-t*290)*math.Sin(2*math.Pi*1180*t)
		v := math.Mod(e.phase+.46, 1) / f
		valve := .12 * math.Exp(-v*220) * math.Sin(2*math.Pi*730*v)
		e.rng ^= e.rng << 13
		e.rng ^= e.rng >> 17
		e.rng ^= e.rng << 5
		n := float64(e.rng)/2147483648. - 1
		e.noiseLP += .15 * (n - e.noiseLP)
		raw := exhaust + knock + valve + .10*e.noiseLP*(.25+.75*math.Exp(-t*35))
		e.dc += .0015 * (raw - e.dc)
		e.low += .32 * ((raw - e.dc) - e.low)
		// Increase pulse audibility while preserving a bounded digital peak.
		x := math.Tanh(3.8*e.low) * e.amp
		q := uint16(int16(clamp(x, -.95, .95) * 32767))
		binary.LittleEndian.PutUint16(b[i*4:], q)
		binary.LittleEndian.PutUint16(b[i*4+2:], q)
	}
	return b
}

// Keep idle only when both real measurement streams are fresh and valid.
// Zero display speed is not evidence of P, and cannot establish vehicle READY.
func dieselModel(s speedSample, p powerSample, now time.Time, gain float64) dualState {
	d := dualState{SpeedKPH: s.KPH, Consumption: p.Value, Unit: p.Unit, Time: now}
	fresh := func(t time.Time) bool { return !t.IsZero() && now.Sub(t) >= 0 && now.Sub(t) <= 3*dualInterval }
	if !s.Valid || !p.Valid || !fresh(s.At) || !fresh(p.At) {
		d.Reason = "missing/stale data: " + s.Err + " " + p.Err
		return d
	}
	if dt := s.At.Sub(p.At); dt > 12*dualInterval/5 || dt < -12*dualInterval/5 {
		d.Reason = "sample time mismatch"
		return d
	}
	switch p.Unit {
	case "kWhPer100Km":
		d.PowerKW = p.Value * s.KPH / 100
	case "kWhPerHour":
		d.PowerKW = p.Value
	default:
		d.Reason = "unknown unit"
		return d
	}
	if math.IsNaN(d.PowerKW) || math.IsInf(d.PowerKW, 0) || math.IsNaN(s.KPH) || math.IsInf(s.KPH, 0) || s.KPH < 0 {
		d.Reason = "invalid data"
		return d
	}
	gain = clamp(gain, 0, dieselMaxGain)
	d.Saturated = math.Abs(p.Value) >= 99.9
	d.Valid = true
	// Do not use auxiliary electrical consumption at standstill as pedal input.
	if s.KPH <= .5 {
		d.RPM = dieselIdle
		d.Gain = gain * .60
		d.Reason = "stationary idle (gear/READY unknown)"
		return d
	}
	load := clamp(d.PowerKW/45, 0, 1)
	blend := clamp((s.KPH-.5)/2.5, 0, 1)
	d.RPM = clamp(dieselIdle+blend*(10*s.KPH+650*math.Sqrt(load)), dieselIdle, 2200)
	d.Gain = gain * (.60 + blend*.40*math.Sqrt(load))
	if d.PowerKW <= 0 {
		d.Gain = gain * (.60 - .12*blend)
	}
	d.Reason = "diesel virtual rpm; estimated electrical load, not motor shaft power"
	return d
}

// Twelve seconds: idle, acceleration, cruise, lift-off, return to idle.
func dieselDemo(gain float64) []byte {
	e := newDiesel()
	var pcm []byte
	for i := 0; i < 240; i++ {
		t := float64(i) / 20
		rpm, g := dieselIdle, .60*gain
		switch {
		case t < 2:
		case t < 6:
			rpm = 650 + (t-2)/4*1450
			g = gain * (.60 + .40*(t-2)/4)
		case t < 8:
			rpm = 2100
			g = gain * .80
		case t < 11:
			rpm = 2100 - (t-8)/3*1450
			g = gain * .48
		}
		pcm = append(pcm, e.block(rpm, g, true)...)
	}
	return pcm
}
