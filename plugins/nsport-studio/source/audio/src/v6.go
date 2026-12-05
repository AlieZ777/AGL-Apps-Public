package main

import (
	"encoding/binary"
	"math"
)

// Original even-fire four-stroke V6 synthesis. Six firings per 720 degrees.
type V6 struct{ phase, rpm, amp, low float64 }

func newV6() *V6 { return &V6{rpm: dieselIdle} }
func (e *V6) block(rpm, gain float64, valid bool) []byte {
	b := make([]byte, dieselFrames*4)
	if !valid || math.IsNaN(rpm) || math.IsNaN(gain) || math.IsInf(rpm, 0) || math.IsInf(gain, 0) {
		*e = *newV6()
		return b
	}
	rpm = clamp(rpm, dieselIdle, 2200)
	gain = clamp(gain, 0, dieselMaxGain)
	for i := 0; i < dieselFrames; i++ {
		tau := .025
		if rpm < e.rpm {
			tau = .09
		}
		e.rpm += (rpm - e.rpm) / (rate * tau)
		e.amp += (gain - e.amp) / (rate * .020)
		e.phase += e.rpm / (120 * rate)
		if e.phase >= 1 {
			e.phase -= 1
		}
		p := 2 * math.Pi * e.phase
		// Dominant 32.5–110 Hz firing tone, restrained upper harmonics and bank texture.
		raw := .72*math.Sin(6*p) + .23*math.Sin(12*p-.65) + .09*math.Sin(18*p-1.1) + .035*math.Sin(24*p-.4) + .07*math.Sin(3*p+.3)
		e.low += .065 * (raw - e.low)
		x := math.Tanh(2.2*e.low) * e.amp
		q := uint16(int16(clamp(x, -.95, .95) * 32767))
		binary.LittleEndian.PutUint16(b[i*4:], q)
		binary.LittleEndian.PutUint16(b[i*4+2:], q)
	}
	return b
}
func v6Demo(gain float64) []byte {
	e := newV6()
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
