package main

import "math"

// All controls are synthetic, with no relationship to vehicle ignition hardware.
// Defaults are decoded before reading existing configuration files.
type ignitionOptions struct {
	Style     int  `json:"style"` // 0 follows driving mode, 1 comfort, 2 cold/sport, 3 race
	Intensity int  `json:"intensity"`
	Roughness int  `json:"roughness"`
	Tail      int  `json:"tail"`
	Random    bool `json:"random"`
}

func defaultIgnition() ignitionOptions { return ignitionOptions{0, 100, 50, 100, true} }
func (o ignitionOptions) valid() bool {
	return o.Style >= 0 && o.Style <= 3 && o.Intensity >= 50 && o.Intensity <= 150 && o.Roughness >= 0 && o.Roughness <= 100 && o.Tail >= 0 && o.Tail <= 150
}

type ignitionPlan struct {
	mode                                                             int
	total, tail, peak, catchAt, flareAt, rough, intensity, tailScale float64
	sputters                                                         int
	variation                                                        float64
}

// Keep a fixed maximum tail of two seconds, below the existing 2.5s watchdog.
func ignitionProfile(o roadOptions, four bool, variation float64) ignitionPlan {
	m := o.Style
	if o.Ignition.Style > 0 {
		m = o.Ignition.Style - 1
	}
	m = int(clamp(float64(m), 0, 2))
	p := ignitionPlan{mode: m, total: []float64{2, 3, 3.5}[m], tail: []float64{.8, 1.5, 2}[m], peak: []float64{1400, 2400, 3200}[m], catchAt: []float64{.50, .85, 1.05}[m], flareAt: []float64{.78, 1.25, 1.48}[m], rough: float64(o.Ignition.Roughness) / 100, intensity: float64(o.Ignition.Intensity) / 100, tailScale: float64(o.Ignition.Tail) / 100, variation: variation}
	if four {
		p.peak = []float64{2200, 3500, 4500}[m]
	}
	p.sputters = int(clamp(math.Round(float64([]int{1, 3, 5}[m])*p.rough*(.85+.3*variation)), 0, float64([]int{1, 3, 5}[m])))
	if m > 0 && p.rough > 0 && p.sputters < 1 {
		p.sputters = 1
	}
	if p.tailScale == 0 {
		p.tail = .15
	} else {
		p.tail = math.Min(2, p.tail*math.Max(.2, p.tailScale))
	}
	// Round to whole PCM blocks so final sample is silent exactly at completion.
	p.tail = math.Ceil(p.tail*20-1e-8) / 20
	p.catchAt += (variation - .5) * .10
	p.flareAt += (variation - .5) * .10
	return p
}

type lifeShape struct {
	active                    bool
	rpm, gain, fade, pressure float64
}

func smoothLife(x float64) float64 { x = clamp(x, 0, 1); return x * x * (3 - 2*x) }
func windowLife(t, d float64) float64 {
	if t <= 0 || t >= d {
		return 0
	}
	return math.Sin(math.Pi * t / d)
}
func (e *sportVoice) beginIgnition(d sportState) {
	o := defaultRoadOptions()
	if d.policy != nil {
		o = *d.policy
	}
	v := .5
	if o.Ignition.Random {
		v = e.random()
	}
	e.life = ignitionProfile(o, e.tb.gears() == 8, v)
	e.roadStart = e.life.total
	e.rpm = 0
	e.amp = 0
	e.lifePhase = "prime"
	e.lifeFade = 0
	e.lifeGain = 0
	e.lifePressure = 0
}
func (e *sportVoice) beginShutdown(d sportState) {
	if e.life.total == 0 {
		o := defaultRoadOptions()
		if d.policy != nil {
			o = *d.policy
		}
		e.life = ignitionProfile(o, e.tb.gears() == 8, .5)
	}
	e.roadEnd = e.life.tail
	e.stopRPM = e.rpm
	e.stopFade = e.lifeFade
	e.stopGain = e.lifeGain
	e.stopPressure = e.lifePressure
	e.lifePhase = "shutdown"
}
func (e *sportVoice) roadLife(d sportState, capGain, base float64) lifeShape {
	p := e.life
	if e.roadEnding {
		if e.roadEnd <= 1e-8 {
			e.lifePhase = "off"
			return lifeShape{true, 0, 0, 0, 0}
		}
		u := clamp(1-e.roadEnd/p.tail, 0, 1)
		e.roadEnd = math.Max(0, e.roadEnd-1./rate)
		e.lifePhase = "shutdown"
		// Unequal final firing cycles with continuous envelope and a falling crank speed.
		flutter := 1 - math.Min(.48, .16*float64(p.mode+1)*p.tailScale)*math.Sin(math.Pi*u)*(.5+.5*math.Sin(2*math.Pi*(6*u-2.2*u*u)))
		fade := e.stopFade * (1 - smoothLife(u)) * flutter
		rpm := e.stopRPM * (1 - smoothLife(u))
		pressure := e.stopPressure*math.Exp(-u*90) + .19*p.tailScale*math.Sin(2*math.Pi*(65*u-25*u*u))*math.Sin(math.Pi*u)*math.Exp(-3*u)
		if e.roadEnd <= 1e-8 {
			fade = 0
			rpm = 0
			e.lifePhase = "off"
		}
		return lifeShape{true, rpm, clamp(e.stopGain, 0, capGain), fade, pressure}
	}
	if e.roadStart <= 1e-8 {
		return lifeShape{}
	}
	t := p.total - e.roadStart
	e.roadStart = math.Max(0, e.roadStart-1./rate)
	// Smoothly yield to the real-time model if the vehicle moves during ignition.
	park := 1 - smoothLife(d.SpeedKPH/6)
	if park <= 0 {
		e.roadStart = 0
		return lifeShape{}
	}
	rpm := d.RPM
	fade := 1.
	pressure := 0.
	flare := 0.
	switch {
	case t < .18:
		e.lifePhase = "prime"
		rpm = 0
		fade = .10 * smoothLife(t/.18)
		pressure = .20 * windowLife(t, .16) * (math.Sin(2*math.Pi*110*t) + .25*math.Sin(2*math.Pi*320*t))
	case t < p.catchAt:
		e.lifePhase = "crank"
		u := (t - .18) / (p.catchAt - .18)
		rpm = 280 * smoothLife(u)
		fade = .10 + .22*smoothLife(u)
		pressure = .30 * windowLife(t-.18, p.catchAt-.18) * (math.Sin(2*math.Pi*(52*t+12*t*t)) + .27*math.Sin(2*math.Pi*240*t))
	case t < p.flareAt:
		e.lifePhase = "catch"
		u := (t - p.catchAt) / (p.flareAt - p.catchAt)
		rpm = 280 + (d.RPM-280)*smoothLife(u)
		fade = .32 + .68*smoothLife(u)
		if p.sputters > 0 {
			fade *= 1 - .75*p.rough*math.Sin(math.Pi*u)*math.Pow(.5+.5*math.Sin(2*math.Pi*float64(p.sputters)*u), 3)
		}
		pressure = .23 * windowLife(u, 1) * math.Sin(2*math.Pi*(48*t+15*t*t))
	default:
		e.lifePhase = "flare"
		u := (t - p.flareAt) / (p.total - p.flareAt)
		flare = smoothLife(u/.22) * (1 - smoothLife((u-.25)/.75))
		rpm = d.RPM + (p.peak-d.RPM)*flare
		fade = 1
		if u > .55 {
			e.lifePhase = "settle"
		}
		// Small, smoothly enveloped exhaust after-fires; no warning-like tones.
		for j := 0; j < p.mode*2; j++ {
			at := .34 + .10*float64(j)
			z := u - at
			if z > 0 && z < .10 {
				pressure += .12 * windowLife(z, .10) * math.Sin(2*math.Pi*(73*z*(p.total-p.flareAt)-19*z*z))
			}
		}
	}
	gain := clamp(base*(1+park*flare*.85*p.intensity), 0, capGain)
	fade = 1 - park*(1-fade)
	pressure *= park * p.intensity
	e.lifeFade, e.lifeGain, e.lifePressure = fade, gain, pressure
	return lifeShape{true, d.RPM + park*(rpm-d.RPM), gain, fade, pressure}
}
