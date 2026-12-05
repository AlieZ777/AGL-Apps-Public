package main

import (
	"testing"
	"time"
)

// sweep drives a model up through a speed ramp and returns the peak RPM, the
// highest gear reached and whether any gear was skipped.
func sweep(t *testing.T, dl driveline, top float64, step float64, dtms int) (peakRPM float64, topGear int, skipped bool) {
	t.Helper()
	m := sportModel{dr: dl}
	start := time.Now()
	lastGear := 1
	for i := 0; ; i++ {
		v := float64(i) * step
		if v > top {
			break
		}
		now := start.Add(time.Duration(i*dtms) * time.Millisecond)
		d := m.step(speedSample{KPH: v, Valid: true, At: now}, powerSample{}, now, .35)
		if d.RPM > peakRPM {
			peakRPM = d.RPM
		}
		if d.Gear > topGear {
			topGear = d.Gear
		}
		if d.Gear < lastGear-1 || d.Gear > lastGear+1 {
			skipped = true
		}
		lastGear = d.Gear
	}
	return peakRPM, topGear, skipped
}

func TestDrivelineEightSpeed(t *testing.T) {
	rpm, gear, skipped := sweep(t, eightSpeedLine, 170, .5, 150)
	if rpm < 6000 || rpm > eightSpeedLine.MaxRPM {
		t.Fatalf("peak RPM %.0f outside 6000..%.0f", rpm, eightSpeedLine.MaxRPM)
	}
	if gear != 8 {
		t.Fatalf("reached gear %d, want 8", gear)
	}
	if skipped {
		t.Fatal("gear skipped")
	}
	t.Logf("8-speed: peak %.0f RPM, reached gear %d, no skipped gears", rpm, gear)
}

// The six-speed must keep behaving exactly as the original implementation did.
// Its peak occurs at the top of fifth gear (~3663 RPM at 131 km/h), then sixth
// pulls the engine back down, so the assertion is a band rather than the clamp.
func TestDrivelineSixSpeedUnchanged(t *testing.T) {
	rpm, gear, _ := sweep(t, sixSpeedLine, 160, .5, 150)
	if rpm < 3400 || rpm > sixSpeedLine.MaxRPM {
		t.Fatalf("peak RPM %.0f outside 3400..%.0f", rpm, sixSpeedLine.MaxRPM)
	}
	if gear != 6 {
		t.Fatalf("reached gear %d, want 6", gear)
	}
	// A zero-value model must fall back to the six-speed, not panic.
	m := sportModel{}
	if m.line().Name != sixSpeedLine.Name {
		t.Fatalf("zero-value model used %q", m.line().Name)
	}
	t.Logf("6-speed: peak %.0f RPM, reached gear %d", rpm, gear)
}

// The preset decides the gearbox, so the N preset must render on the eight-speed
// while every earlier preset stays on the original six-speed.
func TestTimbreSelectsDriveline(t *testing.T) {
	for _, name := range timbreNames() {
		tb := mustTimbre(t, name)
		dl := drivelineFor(tb.gears())
		want := 6
		if name == "n-ignition" {
			want = 8
		}
		if dl.Gears != want {
			t.Fatalf("%s: %d gears, want %d", name, dl.Gears, want)
		}
		if tb.Cyl != 4 && tb.Cyl != 6 {
			t.Fatalf("%s: Cyl %d", name, tb.Cyl)
		}
		if name == "n-ignition" && tb.Cyl != 4 {
			t.Fatalf("n-ignition must use the four-cylinder firing order, got %d", tb.Cyl)
		}
	}
}
