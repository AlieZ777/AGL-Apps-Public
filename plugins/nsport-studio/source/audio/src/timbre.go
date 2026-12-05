package main

// Every constant that shapes the perceived character of the synthetic
// powertrain sound lives here, so it can be tuned and A/B compared without
// touching the oscillator loop. The zero value is NOT valid: always obtain a
// timbre through timbreFor, which falls back to stock.
//
// Harmonic orders are expressed as multiples of the FIRING order, not as fixed
// integers, because the firing order follows the cylinder count:
//
//	Cyl = 6  V6        -> 3 firings per crankshaft revolution, frequency = RPM/20
//	Cyl = 4  inline-4  -> 2 firings per crankshaft revolution, frequency = RPM/30
//
// So H1 is the firing frequency itself, H2 its octave, and so on. The Ioniq 5 N
// "Ignition" theme simulates a four-cylinder engine, which is why this is a
// parameter rather than a constant.
//
// Signal path these fields feed (see sportVoice.block):
//
//	H*     sin(k*Cyl*p) -> bank resonance -> one-pole low pass LpBody
//	bass   firing + crank-3 partials -> one-pole low pass
//	rumble crank-3 partial -> one-pole low pass
//	grit   filtered noise, amplitude modulated at the firing rate
//	Raw*   harmonics injected AFTER the low pass: they set brightness
//	RaspW  band-limited noise mixed in AFTER saturation: broadband roughness
//	Pulse* firing-event sharpening, survives the tanh stage
//	    -> tanh saturation (SatDrive/BodyNorm/SatMakeup) -> peak limiter
//
// Everything is original procedural synthesis; no OEM recording is used.
type timbre struct {
	Name string
	// Cyl is the virtual cylinder count driving the firing order (6 or 4).
	Cyl int
	// Gears selects the virtual gearbox: 6 keeps the original mapping, 8 is the
	// e-Shift style eight-speed with a 7000 RPM redline.
	Gears int

	// Firing-order harmonics fed through the body low pass: 1x, 2x, 3x, 4x, 6x.
	H1, H2, H3, H4, H6 float64
	// Exhaust bank resonance depths modulating the harmonic stack (crank-relative).
	Bank3, Bank1, Bank2 float64
	// Crankshaft-order components added after the bank modulation.
	Crank3, Crank2 float64

	// Upper harmonics injected after the low pass: 1.5x, 2x and 4x the firing rate.
	Raw15, Raw20, Raw40 float64

	// One-pole coefficients. fc ~= alpha/(2*pi)*44100 Hz.
	LpBody, LpBass, LpRumble, LpGrit, LpTexture float64

	// Mixer weights.
	WLow, WBass, WRumble, WGrit, GritMod float64
	// Bass layer balance: firing-order partial vs crank-3 partial.
	BassFire, BassCrank3 float64

	// Broadband exhaust rasp (band-limited noise, added post-saturation).
	RaspW float64

	// Combustion pulse sharpening. sin(Cyl*p)^K is zero-mean and, for odd K,
	// sign-preserving; it narrows each firing event in the time domain, which
	// is the only way to add real top end once tanh saturates the body.
	PulseW, PulseK float64

	// Saturation: drive into tanh, normalization before it, makeup after it.
	// BodyNorm > 1 pulls the body out of hard saturation, which is what lets
	// the harmonic mix survive instead of collapsing to a square wave.
	SatDrive, SatMakeup, BodyNorm float64
	// Mechanical tick amplitude (4x firing rate, gated by the firing order).
	TickW float64

	// Virtual redline (RPM) for the audio-only limiter cut and voice ceiling.
	Redline float64

	// Backfire / overrun pop voicing. The pop is layered on top of the running
	// engine: the bed is ducked while the transient is added.
	//   PopW      transient level (relative to gain); 0.99 competes with the engine
	//   PopDrive  tanh drive on the transient; >3 hard-clips it into a gunshot
	//   PopDuck   how far the engine bed drops under the pop (0..1)
	//   PopAttack attack time of each pulse in seconds; very short reads as a crack
	PopW, PopDrive, PopDuck, PopAttack float64
}

// stock is the original hand-tuned V6 character: very dark and heavily
// saturated. Its numbers must keep matching the pre-timbre code exactly, which
// is why every lever added by the tuning work is disabled here (zero weight,
// unit scale). Verified byte-identical by SHA256 against the pre-refactor
// render.
var stock = timbre{
	Name:  "stock",
	Cyl:   6,
	Gears: 6,

	H1: .90, H2: .16, H3: .045, H4: 0, H6: 0,
	Bank3: .25, Bank1: .11, Bank2: .05,
	Crank3: .36, Crank2: .10,

	Raw15: .16, Raw20: .13, Raw40: 0,

	LpBody: .044, LpBass: .016, LpRumble: .011, LpGrit: .08, LpTexture: .035,

	WLow: 4.5, WBass: 1.12, WRumble: .65, WGrit: .23, GritMod: .7,
	BassFire: .68, BassCrank3: .32,

	RaspW: 0,

	PulseW: 0, PulseK: 1,

	SatDrive: 1.10, SatMakeup: 1.035, BodyNorm: 1,
	TickW: .033,

	Redline: 3750,

	PopW: .99, PopDrive: 3.8, PopDuck: .78, PopAttack: .003,
}

// deep pushes the energy down: bigger displacement feel, roomier low end and
// less rasp. Intended for relaxed cruising and weak mid-bass cabins.
var deep = timbre{
	Name:  "deep",
	Cyl:   6,
	Gears: 6,

	H1: .92, H2: .15, H3: .042, H4: .012, H6: 0,
	Bank3: .22, Bank1: .10, Bank2: .04,
	Crank3: .42, Crank2: .12,

	Raw15: .08, Raw20: .06, Raw40: .015,

	LpBody: .026, LpBass: .013, LpRumble: .009, LpGrit: .06, LpTexture: .028,

	WLow: 5.1, WBass: 1.38, WRumble: .85, WGrit: .18, GritMod: .55,
	BassFire: .72, BassCrank3: .38,

	RaspW: .020,

	PulseW: .18, PulseK: 5,

	SatDrive: .95, SatMakeup: 1.05, BodyNorm: 2.2,
	TickW: .020,

	Redline: 3750,

	PopW: .44, PopDrive: 1.5, PopDuck: .40, PopAttack: .007,
}

// balanced restores the missing midrange so the firing order and the individual
// combustion events are audible instead of a saturated shimmer.
var balanced = timbre{
	Name:  "balanced",
	Cyl:   6,
	Gears: 6,

	H1: .70, H2: .34, H3: .26, H4: .130, H6: .060,
	Bank3: .25, Bank1: .11, Bank2: .05,
	Crank3: .30, Crank2: .08,

	Raw15: .20, Raw20: .17, Raw40: .160,

	LpBody: .078, LpBass: .018, LpRumble: .011, LpGrit: .11, LpTexture: .060,

	WLow: 4.1, WBass: .98, WRumble: .58, WGrit: .24, GritMod: .70,
	BassFire: .64, BassCrank3: .34,

	RaspW: .060,

	PulseW: .30, PulseK: 9,

	SatDrive: 1.04, SatMakeup: 1.02, BodyNorm: 2.4,
	TickW: .038,

	Redline: 3750,

	PopW: .48, PopDrive: 1.7, PopDuck: .42, PopAttack: .006,
}

// crisp is the aggressive V6: bright upper harmonics, hard rasp, motorsport
// character. Stop if it ever sounds like a two-stroke.
var crisp = timbre{
	Name:  "crisp",
	Cyl:   6,
	Gears: 6,

	H1: .60, H2: .42, H3: .34, H4: .200, H6: .100,
	Bank3: .30, Bank1: .12, Bank2: .06,
	Crank3: .22, Crank2: .06,

	Raw15: .28, Raw20: .24, Raw40: .220,

	LpBody: .150, LpBass: .020, LpRumble: .012, LpGrit: .16, LpTexture: .110,

	WLow: 3.5, WBass: .82, WRumble: .46, WGrit: .30, GritMod: .85,
	BassFire: .60, BassCrank3: .30,

	RaspW: .100,

	PulseW: .40, PulseK: 13,

	SatDrive: 1.08, SatMakeup: 1.03, BodyNorm: 2.6,
	TickW: .048,

	Redline: 3750,

	PopW: .52, PopDrive: 1.8, PopDuck: .46, PopAttack: .005,
}

// nIgnition approximates the IONIQ 5 N "Ignition" theme: a four-cylinder
// internal-combustion simulation with a high redline and an aggressive top end.
// Cyl = 4 halves the firing rate for the same RPM, so the whole harmonic bed
// sits an octave-plus lower than the V6 presets at identical RPM.
var nIgnition = timbre{
	Name:  "n-ignition",
	Cyl:   4,
	Gears: 8,

	H1: .72, H2: .38, H3: .24, H4: .150, H6: .085,
	Bank3: .24, Bank1: .11, Bank2: .05,
	Crank3: .26, Crank2: .07,

	Raw15: .26, Raw20: .23, Raw40: .190,

	LpBody: .100, LpBass: .019, LpRumble: .012, LpGrit: .13, LpTexture: .085,

	WLow: 4.0, WBass: .92, WRumble: .54, WGrit: .28, GritMod: .78,
	BassFire: .66, BassCrank3: .31,

	RaspW: .075,

	PulseW: .34, PulseK: 11,

	SatDrive: 1.06, SatMakeup: 1.01, BodyNorm: 2.3,
	TickW: .044,

	Redline: 6800,

	PopW: .62, PopDrive: 1.9, PopDuck: .44, PopAttack: .005,
}

var timbres = []timbre{stock, deep, balanced, crisp, nIgnition}

// timbreFor resolves a name. An unknown name returns stock and false so the
// caller can tell "silently defaulted" from "explicitly requested stock".
func timbreFor(name string) (timbre, bool) {
	for _, t := range timbres {
		if t.Name == name {
			return t, true
		}
	}
	return stock, false
}

func timbreNames() []string {
	out := make([]string, len(timbres))
	for i, t := range timbres {
		out[i] = t.Name
	}
	return out
}

// gears returns the virtual gear count, defaulting to the original six-speed.
func (t timbre) gears() int {
	if t.Gears == 0 {
		return 6
	}
	return t.Gears
}

// firingOrder returns the cylinder count, falling back to the V6 order for a
// zero value so a partially filled timbre can never divide by zero.
func (t timbre) firingOrder() float64 {
	if t.Cyl == 0 {
		return 6
	}
	return float64(t.Cyl)
}
