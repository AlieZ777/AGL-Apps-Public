package main

// driveline is the virtual gearbox used to derive RPM from speed. Only measured
// speed drives it: no real gear, pedal, brake or motor input is read.
//
// The eight-speed is what N e-Shift simulates on the IONIQ 5 N: short low gears,
// a much higher redline and closely spaced upper ratios. It is a virtual model
// only; nothing here can change the vehicle.
type driveline struct {
	Name   string
	Gears  int
	Up     []float64 // upshift speed (km/h) out of each gear; len = Gears-1
	Ratio  []float64 // virtual RPM per km/h; len = Gears
	Idle   float64
	MaxRPM float64
}

// sixSpeedLine reproduces the original six-gear mapping exactly, so every
// existing preset and test keeps its previous behaviour.
var sixSpeedLine = driveline{
	Name:   "6-speed",
	Gears:  6,
	Up:     []float64{34, 54, 76, 101, 126},
	Ratio:  []float64{79, 53, 39, 30, 23, 18},
	Idle:   650,
	MaxRPM: 3800,
}

// eightSpeedLine: gear 1 reaches the 7000 RPM virtual redline at 41 km/h, and
// each upshift drops the engine onto the next ratio (e.g. 41 km/h shifts
// 7000 -> 5278 RPM), which is the audible "gear drop" N e-Shift emulates.
var eightSpeedLine = driveline{
	Name:   "8-speed",
	Gears:  8,
	Up:     []float64{41, 57, 73, 90, 110, 131, 154},
	Ratio:  []float64{150, 108, 84, 68, 56, 47, 40, 34},
	Idle:   850,
	MaxRPM: 7000,
}

func drivelineFor(gears int) driveline {
	if gears >= 8 {
		return eightSpeedLine
	}
	return sixSpeedLine
}

// line returns the driveline in use, defaulting to the original six-speed so a
// zero-value model behaves exactly as it did before the split.
func (m *sportModel) line() driveline {
	if len(m.dr.Up) == 0 {
		return sixSpeedLine
	}
	return m.dr
}

// reset clears per-sample state but keeps the selected driveline.
func (m *sportModel) reset() {
	dr, options := m.dr, m.options
	*m = sportModel{dr: dr, options: options}
}
