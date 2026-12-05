package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// All gear and RPM values are virtual, derived exclusively from valid speed.
// Power is optional, asynchronously sampled, and only gates coast effects.
type sportState struct {
	speedOnlyState
	Rapid         bool    `json:"rapid_deceleration"`
	Accel         float64 `json:"accel_est_m_s2"`
	Gear          int     `json:"virtual_gear"`
	Shift         string  `json:"shift,omitempty"`
	Coast         bool    `json:"coast_effect"`
	Pop           bool    `json:"backfire"`
	PowerKW       float64 `json:"battery_kw_estimate"`
	PowerValid    bool    `json:"power_valid"`
	DemoEvent     string  `json:"demo_event,omitempty"`
	Regen         float64 `json:"regen_kwh_h"`
	RegenValid    bool    `json:"regen_valid"`
	PopStrength   float64 `json:"pop_strength,omitempty"`
	SynthRPM      float64 `json:"synth_rpm"`
	IgnitionPhase string  `json:"ignition_phase"`
	outputCap     float64
	policy        *roadOptions
}
type sportModel struct {
	gear                   int
	prevSpeed              float64
	prevAt                 time.Time
	accel                  float64
	lastShift, lastPop     time.Time
	powerAt                time.Time
	highLoad, armed, coast bool
	// dr selects the virtual gearbox; empty means the original six-speed.
	dr             driveline
	options        *roadOptions
	regenTier      int
	motionSampleAt time.Time
	rapidUntil     time.Time
	rawAccel       float64
}

func (m *sportModel) step(s speedSample, p powerSample, now time.Time, gain float64) sportState {
	d := sportState{speedOnlyState: speedOnlyModel(s, now, gain)}
	if !d.Valid {
		m.reset()
		return d
	}
	dl := m.line()
	if m.gear == 0 {
		m.gear = 1
		for m.gear <= len(dl.Up) && s.KPH >= dl.Up[m.gear-1] {
			m.gear++
		}
	}
	if m.options != nil {
		// A faster HTTP poll may observe duplicate speed values. Estimate
		// acceleration between actual changes rather than duplicate replies.
		if s.At.After(m.motionSampleAt) {
			m.motionSampleAt = s.At
			if m.prevAt.IsZero() {
				m.prevSpeed = s.KPH
				m.prevAt = s.At
			} else if math.Abs(s.KPH-m.prevSpeed) >= .02 {
				dt := s.At.Sub(m.prevAt).Seconds()
				if dt > 0 && dt < .6 {
					m.rawAccel = clamp((s.KPH-m.prevSpeed)/3.6/dt, -12, 8)
					m.accel = .55*m.accel + .45*m.rawAccel
					if m.options.smart && m.rawAccel < -1.6 {
						m.rapidUntil = now.Add(850 * time.Millisecond)
					}
					if m.rawAccel > .45 {
						m.rapidUntil = time.Time{}
					}
				} else {
					m.accel = 0
				}
				m.prevSpeed = s.KPH
				m.prevAt = s.At
			} else if s.At.Sub(m.prevAt) > 200*time.Millisecond {
				m.accel *= .75
			}
		}
	} else {
		if s.At.After(m.prevAt) {
			if !m.prevAt.IsZero() {
				dt := s.At.Sub(m.prevAt).Seconds()
				if dt > 0 && dt < .6 {
					m.accel = .55*m.accel + .45*(s.KPH-m.prevSpeed)/3.6/dt
				} else {
					m.accel = 0
				}
			}
			m.prevSpeed = s.KPH
			m.prevAt = s.At
		}
	}
	d.Accel = m.accel
	d.Rapid = m.accel < -2.4 && s.KPH > 8
	smart := m.options != nil && m.options.smart
	if smart {
		d.Rapid = s.KPH > 8 && (m.accel < -1.6 || now.Before(m.rapidUntil))
	}
	shiftWait := 850 * time.Millisecond
	downHyst := 9.0
	rapidWait := 280 * time.Millisecond
	if m.options != nil {
		shiftWait = time.Duration(m.options.UpInterval) * time.Millisecond
		downHyst = float64(m.options.DownHyst)
		rapidWait = time.Duration(m.options.RapidInterval) * time.Millisecond
	}
	upThreshold := func(i int) float64 {
		if smart {
			return adaptiveUp(dl, i, m.accel, m.options.Style)
		}
		return dl.Up[i]
	}
	if smart && d.Rapid {
		downHyst = 3
	}
	if d.Rapid && m.gear > 1 && s.KPH < dl.Up[m.gear-2]-downHyst {
		shiftWait = rapidWait
	}
	if now.Sub(m.lastShift) >= shiftWait {
		if m.gear <= len(dl.Up) && s.KPH >= upThreshold(m.gear-1) && (!smart || !d.Rapid && m.accel >= -.25) {
			m.gear++
			d.Shift = "up"
		} else if m.gear > 1 && s.KPH < dl.Up[m.gear-2]-downHyst {
			m.gear--
			d.Shift = "down"
		}
		if d.Shift != "" {
			m.lastShift = now
		}
	}
	if s.KPH < 1 {
		d.Rapid = false
		d.Shift = ""
		m.gear = 1
		m.coast = false
		m.armed = false
		m.highLoad = false
	}
	d.Gear = m.gear
	d.RPM = clamp(dl.Idle+dl.Ratio[m.gear-1]*s.KPH, dl.Idle, dl.MaxRPM)
	// The power channel must never influence RPM, gear, or the normal gain curve.
	age := now.Sub(p.At)
	d.PowerValid = p.Valid && !p.At.IsZero() && age >= 0 && age <= 1500*time.Millisecond && !math.IsNaN(p.Value) && !math.IsInf(p.Value, 0)
	if d.PowerValid {
		switch p.Unit {
		case "kWhPer100Km":
			d.PowerKW = p.Value * s.KPH / 100
		case "kWhPerHour":
			d.PowerKW = p.Value
		default:
			d.PowerValid = false
		}
	}
	if m.options == nil {
		if !d.PowerValid || s.KPH < 8 || m.accel > .20 {
			m.coast = false
			if !d.PowerValid || s.KPH < 8 {
				m.armed = false
				m.highLoad = false
			}
		}
		if d.PowerValid && p.At.After(m.powerAt) {
			m.powerAt = p.At
			if d.PowerKW > 4 && s.KPH >= 8 {
				m.highLoad = true
				m.armed = true
				m.coast = false
			}
			if d.PowerKW <= 0.5 && s.KPH >= 8 && m.accel <= .20 {
				m.coast = true
				if m.armed && m.highLoad && now.Sub(m.lastPop) > 1800*time.Millisecond {
					d.Pop = true
					m.lastPop = now
				}
				m.armed = false
				m.highLoad = false
			} else if d.PowerKW > 1.5 {
				m.coast = false
			}
		}
		d.Coast = m.coast && d.PowerValid && s.KPH >= 8 && m.accel <= .20
	}
	if m.options != nil {
		if smart {
			m.smartRegen(&d, s, p, now)
		} else {
			m.regenStep(&d, s, p, now)
		}
		// Only RPM interpolation uses bounded speed extrapolation; never shift on a prediction.
		if s.KPH >= 1 {
			lead := clamp(now.Sub(m.prevAt).Seconds()+.05, 0, .12)
			pred := clamp(s.KPH+clamp(m.accel*3.6*lead, -2, 2), 0, 250)
			d.RPM = clamp(dl.Idle+dl.Ratio[m.gear-1]*pred, dl.Idle, dl.MaxRPM)
		}
		d.Reason = "speed-only RPM/gear; signed regen display threshold; no measured pedal"
	} else {
		d.Reason = "speed-only RPM/gear; optional consumption coast gate; no measured pedal"
	}
	return d
}

// Bounded, independently varied synthetic exhaust clusters. Audio only.
const shiftDuration = .48
const popDuration = 2.4

type exhaustPulse struct{ on, weight, hz, decay, tail float64 }
type sportVoice struct {
	phase, rpm, amp, low, noiseLow, shiftTime, popTime, boom                                      float64
	texture, bass, grit, drift                                                                    float64
	rng                                                                                           uint32
	shift                                                                                         string
	pulses                                                                                        [20]exhaustPulse
	burstDuration, shiftLength, shiftBoost, intake, rumble                                        float64
	count                                                                                         int
	age, turbo, turboPhase, gearPhase, valve, airSlow, airFast, shiftClick, release, limiterPhase float64
	wasCoast                                                                                      bool
	regenPopScale                                                                                 float64
	pulseKind                                                                                     [20]int
	startup, shutdown                                                                             float64
	roadStart, roadEnd                                                                            float64
	roadEnding                                                                                    bool
	life                                                                                          ignitionPlan
	lifePhase                                                                                     string
	lifeFade, lifeGain, lifePressure, stopRPM, stopFade, stopGain, stopPressure                   float64
	// tb selects the tonal character; seed is 0 for a time-based PRNG (runtime)
	// or a fixed value for reproducible offline renders.
	tb   timbre
	seed uint32
	mix  tuning
}

func newSportVoice() *sportVoice {
	return newSportVoiceTuned(stock, 0)
}

// newSportVoiceTuned builds a voice with an explicit timbre. A non-zero seed
// makes every random layer reproducible, which is what offline A/B renders use
// so two presets differ only by their parameters.
func newSportVoiceTuned(tb timbre, seed uint32) *sportVoice {
	e := &sportVoice{rpm: 650, tb: tb, seed: seed, mix: defaultTuning()}
	e.reseed()
	return e
}

func (e *sportVoice) reseed() {
	if e.seed != 0 {
		e.rng = e.seed | 1
		return
	}
	e.rng = uint32(time.Now().UnixNano()) | 1
}

// reset clears all synthesis state but keeps the selected timbre and seed
// policy, so a muted block cannot silently fall back to the stock character.
func (e *sportVoice) reset() {
	tb, seed, mix := e.tb, e.seed, e.mix
	*e = sportVoice{rpm: 650, tb: tb, seed: seed, mix: mix}
	e.reseed()
}
func (e *sportVoice) random() float64 {
	e.rng = 1664525*e.rng + 1013904223
	return float64(e.rng>>8) / 16777216
}
func (e *sportVoice) newBurst() { e.burst(false) }
func (e *sportVoice) burst(rapid bool) {
	e.pulses = [20]exhaustPulse{}
	// Each lift selects a distinct 3..7 pulse cluster with uneven cadence.
	e.count = 4 + int(e.random()*5)
	e.burstDuration = 1.55
	if rapid {
		e.count = 8 + int(e.random()*5)
		e.burstDuration = popDuration
	}
	on := 0.
	for j := 0; j < e.count; j++ {
		if j > 0 {
			on += .085 + .075*e.random()
			if j%3 == 2 {
				on += .055 * e.random()
			}
		}
		e.pulses[j] = exhaustPulse{on: on, weight: .78 + .22*e.random(), hz: 44 + 26*e.random(), decay: .052 + .034*e.random(), tail: .19 + .045*e.random()}
	}
	for j := 0; j < e.count; j++ {
		e.pulseKind[j] = int(e.random() * 4)
	}
	scale := pct(e.mix.Tail)
	e.burstDuration *= scale
	for j := 0; j < e.count; j++ {
		e.pulses[j].on *= scale
		e.pulses[j].decay *= scale
		e.pulses[j].tail *= scale
	}
	e.popTime = e.burstDuration
}
func (e *sportVoice) block(d sportState) []byte {
	b := make([]byte, dieselFrames*4)
	if !d.Valid || math.IsNaN(d.RPM) || math.IsNaN(d.Gain) || math.IsInf(d.RPM, 0) || math.IsInf(d.Gain, 0) {
		e.reset()
		return b
	}
	if d.Shift != "" {
		e.shiftLength = shiftDuration
		e.shiftBoost = 160
		if d.Shift == "down" {
			e.shiftLength = .24
			e.shiftBoost = 310
			if d.Rapid {
				e.shiftLength = .25
				e.shiftBoost = 520 + 180*e.random()
			}
		}
		if d.policy != nil && d.Shift == "down" {
			e.shiftBoost *= float64(d.policy.DownBlip) / 100
			if d.policy.smart && d.Rapid {
				e.shiftLength = .19
				e.shiftBoost *= 1.35
			}
		}
		e.shiftLength *= pct(e.mix.Shift)
		e.shiftTime = e.shiftLength
		e.shift = d.Shift
		e.shiftClick = .045
	}
	if d.Pop && d.Coast {
		if d.policy != nil {
			e.regenBurst(d)
		} else {
			e.burst(d.Rapid)
		}
	}
	if !d.Coast {
		e.popTime = 0
		e.release = 0
	}
	if d.Coast && !e.wasCoast {
		e.release = .36
	}
	e.wasCoast = d.Coast
	if d.DemoEvent == "start" {
		e.startup = 1.1
	}
	if d.DemoEvent == "stop" {
		e.shutdown = 1.2
	}

	if d.DemoEvent == "road-start" {
		e.beginIgnition(d)
		e.roadEnding = false
		e.roadEnd = 0
	}
	if d.DemoEvent == "road-stop" {
		e.roadStart = 0
		e.beginShutdown(d)
		e.roadEnding = true
		e.popTime, e.release, e.shiftTime, e.shiftClick = 0, 0, 0, 0
	}
	capGain := dieselMaxGain
	if d.outputCap > 0 {
		capGain = d.outputCap
	}
	baseGain := clamp(d.Gain, 0, capGain)
	tb := e.tb
	// Firing order and voice ceiling follow the timbre, so a four-cylinder
	// preset (IONIQ 5 N "Ignition") revs to a different ceiling than the V6.
	ord := tb.firingOrder()
	ceil := math.Max(tb.Redline+550, 4300)
	for i := 0; i < dieselFrames; i++ {
		target := d.RPM
		gain := baseGain
		g := gain
		life := e.roadLife(d, capGain, baseGain)
		if !life.active {
			e.lifePhase = "running"
			e.lifeFade = 1
			e.lifeGain = baseGain
			e.lifePressure = 0
		}
		if life.active {
			target = life.rpm
			gain = life.gain
			g = gain
		}
		e.age += 1. / rate
		// A small idle fluctuation follows the virtual engine, never a measured pedal.
		if d.SpeedKPH < 1 && target < 800 {
			target += 15*math.Sin(2*math.Pi*.83*e.age) + 9*math.Sin(2*math.Pi*1.71*e.age)
		}
		if e.startup > 0 {
			u := 1 - e.startup/1.1
			target += 680 * math.Sin(math.Pi*u)
			g *= clamp(u*6, 0, 1)
		}
		if e.shutdown > 0 {
			g *= e.shutdown / 1.2
			target = 650
		}

		if d.Coast {
			g *= .28
		}
		tau := .025
		if target < e.rpm {
			tau = .065
		}
		if d.policy != nil && d.SpeedKPH < 50 {
			tau = .045
			if target < e.rpm {
				tau = .075
			}
		}
		if e.shiftTime > 0 {
			u := e.shiftTime / e.shiftLength
			g *= 1 - .22*math.Sin(math.Pi*u)
			if e.shift == "down" {
				target += e.shiftBoost * math.Sin(math.Pi*u)
				g = gain * (.52 + .48*math.Sin(math.Pi*u))
			}
			if e.shift == "up" {
				tau = .19 * pct(e.mix.Shift)
			} else {
				tau = .035 * pct(e.mix.Shift)
			}
			e.shiftTime = math.Max(0, e.shiftTime-1./rate)
		}
		floor := 650.
		if life.active {
			floor = 0
		}
		target = clamp(target, floor, ceil)
		e.rpm += (target - e.rpm) / (rate * tau)
		ampTau := .018
		if d.policy != nil && d.SpeedKPH < 50 {
			ampTau = .035
		}
		e.amp += (g - e.amp) / (rate * ampTau)
		e.phase += e.rpm / (120 * rate)
		e.phase -= math.Floor(e.phase)
		p := 2 * math.Pi * e.phase
		// Rounded firing harmonics plus independent bank / exhaust resonances.
		// No fixed low-frequency test tones; all bed components track engine RPM.
		n := 2*e.random() - 1
		e.texture += tb.LpTexture * (n - e.texture)
		e.drift += .0009 * (n - e.drift)
		bank := 1 + tb.Bank3*math.Sin(3*p+.5) + tb.Bank1*math.Sin(p+.3) + tb.Bank2*math.Sin(2*p)
		raw := bank*(tb.H1*math.Sin(ord*1*p)+tb.H2*math.Sin(ord*2*p-.65)+tb.H3*math.Sin(ord*3*p-1.1)+
			tb.H4*math.Sin(ord*4*p-.8)+tb.H6*math.Sin(ord*6*p-1.3)) +
			tb.Crank3*math.Sin(3*p+.3) + tb.Crank2*math.Sin(2*p-.4)
		e.low += tb.LpBody * (raw - e.low)
		e.bass += tb.LpBass * (tb.BassFire*math.Sin(ord*1*p-.7) + tb.BassCrank3*math.Sin(3*p+.8) - e.bass)
		e.grit += tb.LpGrit * (e.texture - e.grit)
		e.rumble += tb.LpRumble * (math.Sin(3*p-.35) - e.rumble)
		e.intake += .065 * (n - e.intake)
		body := tb.WLow*e.low + tb.WBass*e.bass + tb.WRumble*e.rumble + tb.WGrit*e.grit*(1+tb.GritMod*math.Sin(ord*1*p)) +
			tb.Raw15*math.Sin(ord*1.5*p+.4) + tb.Raw20*math.Sin(ord*2*p-.9) + tb.Raw40*math.Sin(ord*4*p-.7)
		// Narrowing each firing event sharpens the attack and is what survives
		// the tanh stage; tiny added harmonics do not (they are swamped by the
		// fundamental). Odd K keeps the term zero-mean.
		body += tb.PulseW * math.Pow(math.Sin(ord*1*p), tb.PulseK)
		body += pct(e.mix.Intake) * .38 * e.intake * clamp(d.Accel/2, 0, 1) * (.45 + .55*math.Sin(ord*1*p)*math.Sin(ord*1*p))
		// Separate original synthesized layers: straight-cut gear whine, turbo air,
		// virtual exhaust valve, combustion harmonics and restrained mechanical tick.
		drive := clamp(d.Accel/2.5, 0, 1)
		if d.Coast {
			drive = 0
		}
		boost := drive * clamp(e.rpm/2600, 0, 1)
		e.turbo += (boost - e.turbo) / (rate * .18)
		e.valve += (clamp((e.rpm-1250)/2200+.35*drive, 0, 1) - e.valve) / (rate * .15)
		e.airFast += .19 * (n - e.airFast)
		e.airSlow += .017 * (n - e.airSlow)
		air := e.airFast - e.airSlow
		e.turboPhase = math.Mod(e.turboPhase+(380+1050*e.turbo)/rate, 1)
		e.gearPhase = math.Mod(e.gearPhase+(85+8*d.SpeedKPH+16*float64(d.Gear))/rate, 1)
		gearAud := clamp(d.SpeedKPH/20, 0, 1) * (.035 + .045*drive)
		// Subtle gearing tone, not a warning or simulated tire/ABS sound.
		gears := gearAud * (math.Sin(2*math.Pi*e.gearPhase) + .25*math.Sin(4*math.Pi*e.gearPhase))
		turbo := e.turbo * (.055*math.Sin(2*math.Pi*e.turboPhase) + .22*air)
		intake := drive * (.30*e.airSlow + .085*math.Sin(3*p-.8))
		valve := e.valve * (.43*e.bass + .12*math.Sin(ord*2*p-.5))
		tick := tb.TickW * math.Sin(ord*4*p) * math.Pow(.5+.5*math.Sin(ord*1*p), 6)
		// RaspW adds band-limited roughness after saturation so the top end is
		// real noise, not more harmonics of a saturated low-passed stack.
		sat := math.Tanh(tb.SatDrive * (body + valve + intake*pct(e.mix.Intake)) / tb.BodyNorm)
		x := (sat*tb.SatMakeup + gears*pct(e.mix.GearWhine) + turbo*pct(e.mix.Turbo) + tick + tb.RaspW*air) * e.amp
		// Audio-only redline cut; it cannot change speed, gear or any vehicle setting.
		e.limiterPhase = math.Mod(e.limiterPhase+12./rate, 1)
		if d.RPM >= tb.Redline && !d.Coast && e.shiftTime <= 0 {
			if e.limiterPhase < .34 {
				x *= .38
			}
		}
		if e.shiftClick > 0 {
			u := .045 - e.shiftClick
			x += gain * pct(e.mix.Mechanical) * .075 * math.Exp(-u/.011) * (math.Sin(2*math.Pi*180*u) + .45*air)
			e.shiftClick = math.Max(0, e.shiftClick-1./rate)
		}
		if e.release > 0 {
			u := .36 - e.release
			x += gain * pct(e.mix.Turbo) * .24 * math.Sin(math.Pi*u/.36) * air
			e.release = math.Max(0, e.release-1./rate)
		}
		if e.startup > 0 {
			u := 1.1 - e.startup
			if u < .26 {
				x += gain * .13 * math.Sin(2*math.Pi*76*u) * math.Sin(math.Pi*u/.26)
			}
			e.startup = math.Max(0, e.startup-1./rate)
		}
		if e.shutdown > 0 {
			u := 1.2 - e.shutdown
			if u > .9 {
				x += gain * .012 * air * math.Sin(math.Pi*(u-.9)/.3)
			}
			e.shutdown = math.Max(0, e.shutdown-1./rate)
			if e.shutdown == 0 {
				e.amp = 0
			}
		}

		if e.popTime > 0 {
			t := e.burstDuration - e.popTime
			e.noiseLow += .037 * (n - e.noiseLow)
			transient, envelope := 0., 0.
			for j := 0; j < e.count; j++ {
				z := e.pulses[j]
				a := t - z.on
				if a >= 0 && a < z.tail {
					env := z.weight * math.Min(a/tb.PopAttack, 1) * math.Exp(-a/z.decay) * math.Min((z.tail-a)/.015, 1)
					// Variable 55–83 Hz pressure pulse, low exhaust resonance and restrained crack.
					f := z.hz
					pressure := math.Sin(2 * math.Pi * (f*a - 45*a*a))
					low := math.Sin(2*math.Pi*(.68*f)*a - .2)
					crack := math.Sin(2*math.Pi*1.65*f*a + .2)
					switch e.pulseKind[j] {
					case 0:
						transient += env * (1.35*pressure + .62*low + .35*e.noiseLow) // heavy
					case 1:
						transient += env * (.85*pressure + .45*crack + .20*n + .7*e.noiseLow) // crisp
					case 2:
						transient += env * (1.15*pressure + .25*crack + .48*low) * (1 + .25*math.Sin(2*math.Pi*27*a)) // flutter
					case 3:
						transient += env * (1.05*pressure + .72*low + .38*e.noiseLow + .18*math.Sin(2*math.Pi*2.2*f*a)) // tail
					}
					envelope += env
				}
			}
			x *= 1 - tb.PopDuck*clamp(envelope, 0, 1)
			// Compress only the transient; preserve the existing peak safety ceiling.
			// A high PopDrive turns this into a clipped gunshot; lower values keep
			// the pressure pulse round and read as an exhaust burble instead.
			popScale := 1.0
			if d.policy != nil {
				popScale = e.regenPopScale
			}
			x += gain * tb.PopW * popScale * math.Tanh(tb.PopDrive*transient)
			e.popTime = math.Max(0, e.popTime-1./rate)
		}
		// Same running voice and oscillator phase for lifecycle accents. Fade
		// the entire mix, including the last exhaust pulse, into silence.
		if life.active {
			x = (x + gain*life.pressure) * life.fade
		}
		// Gentle peak limiter with continuous knee; no digital clipping.
		if gain > 0 && math.Abs(x) > gain*.92 {
			x = math.Copysign(gain*(.92+.079*math.Tanh((math.Abs(x)/gain-.92)/.079)), x)
		}

		q := uint16(int16(clamp(x, -gain, gain) * 32767))
		binary.LittleEndian.PutUint16(b[i*4:], q)
		binary.LittleEndian.PutUint16(b[i*4+2:], q)
	}
	return b
}
func runSport(tb timbre, mode string, seconds int, gain float64, confirmed bool, logPath string) error {
	if seconds < 5 || seconds > 90 {
		return errors.New("seconds must be 5..90")
	}
	play := mode == "speed-play"
	if play {
		if !confirmed {
			return errors.New("confirm OEM audio priority independently while parked; closed-course passenger operation only")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		v, err := getSpeed(ctx)
		cancel()
		if err != nil {
			return err
		}
		k, err := parseSpeed(v)
		if err != nil {
			return err
		}
		if k > .5 {
			return errors.New("start stopped in P with parking brake")
		}
	}
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, time.Duration(seconds)*time.Second)
	defer cancel()
	sc := make(chan speedSample, 1)
	pc := make(chan powerSample, 1)
	go speedPoll(ctx, sc)
	go powerPoll(ctx, pc)
	fmt.Fprintln(os.Stderr, "V6 RACE PRO: speed RPM/gear; asynchronous consumption coast effects only; log:", logPath)
	stream := func(w io.Writer) error {
		e := newSportVoiceTuned(tb, 0)
		m := sportModel{dr: drivelineFor(tb.gears())}
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		var s speedSample
		var p powerSample
		var last time.Time
		for ctx.Err() == nil {
			if !play {
				select {
				case <-ctx.Done():
					return nil
				case <-tick.C:
				}
			}
			select {
			case s = <-sc:
			default:
			}
			select {
			case p = <-pc:
			default:
			}
			d := m.step(s, p, time.Now(), gain)
			if !s.At.Equal(last) || d.Shift != "" || d.Pop {
				if err := enc.Encode(d); err != nil {
					return err
				}
				fmt.Fprintf(os.Stderr, "speed=%.2f gear=%d rpm=%.0f coast=%t pop=%t power_valid=%t valid=%t\n", d.SpeedKPH, d.Gear, d.RPM, d.Coast, d.Pop, d.PowerValid, d.Valid)
				last = s.At
			}
			if play {
				b := e.block(d)
				n, err := w.Write(b)
				if err != nil {
					return err
				}
				if n != len(b) {
					return io.ErrShortWrite
				}
			}
		}
		return nil
	}
	if play {
		return withPlayerBufferMode(ctx, stream, "300000", "50000", true)
	}
	return stream(io.Discard)
}
func sportDemo(gain float64) []byte {
	e := newSportVoice()
	m := sportModel{}
	var out []byte
	start := time.Now()
	for i := 0; i < 320; i++ {
		t := float64(i) / 20
		v := 0.
		kw := 0.
		switch {
		case t < 1:
		case t < 9:
			v = (t - 1) * 13.125
			kw = 20
		case t < 10:
			v = 105
			kw = 12
		case t < 15:
			v = math.Max(10, 105-(t-10)*27)
			kw = -8
		default:
			v = 10 - (t-15)*10
			kw = -2
		}
		now := start.Add(time.Duration(i) * 50 * time.Millisecond)
		s := speedSample{KPH: v, Valid: true, At: now}
		p := powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: now}
		out = append(out, e.block(m.step(s, p, now, gain))...)
	}
	return out
}
func sportPreview(tb timbre, gain float64, seed uint32, parked bool) error {
	if !parked {
		return errors.New("preview requires -parked")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 34*time.Second)
	defer cancel()
	b := proDemoWith(gain, newSportVoiceTuned(tb, seed))
	return withPlayerBufferMode(ctx, func(w io.Writer) error { _, err := w.Write(b); return err }, "300000", "50000", true)
}
