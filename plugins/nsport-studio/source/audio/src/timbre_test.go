package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// render is a fixed-seed 30 s render so presets are compared on identical input.
func render(t *testing.T, name string) []byte {
	t.Helper()
	tb, ok := timbreFor(name)
	if !ok {
		t.Fatalf("unknown timbre %q", name)
	}
	return proDemoWith(.35, newSportVoiceTuned(tb, 12345))
}

// brightness is the ratio of first-difference energy to total energy: it rises
// monotonically as high-frequency content increases, which is exactly what the
// timbre presets are supposed to change.
func brightness(b []byte) float64 {
	var total, diff float64
	prev := 0.0
	for i := 0; i+3 < len(b); i += 4 {
		x := float64(int16(binary.LittleEndian.Uint16(b[i:]))) / 32768
		total += x * x
		d := x - prev
		diff += d * d
		prev = x
	}
	if total == 0 {
		return 0
	}
	return diff / total
}

func peak(b []byte) float64 {
	p := 0.0
	for i := 0; i+1 < len(b); i += 2 {
		if v := math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:])))) / 32767; v > p {
			p = v
		}
	}
	return p
}

func TestTimbreUnknownFallsBackToStock(t *testing.T) {
	tb, ok := timbreFor("no-such-timbre")
	if ok || tb.Name != "stock" {
		t.Fatalf("fallback = %q ok=%t", tb.Name, ok)
	}
	for _, name := range timbreNames() {
		if _, ok := timbreFor(name); !ok {
			t.Fatalf("%q missing from lookup", name)
		}
	}
}

func TestTimbreIsDeterministic(t *testing.T) {
	a := render(t, "crisp")
	b := render(t, "crisp")
	if !bytes.Equal(a, b) {
		t.Fatal("same seed produced different audio")
	}
	c := proDemoWith(.35, newSportVoiceTuned(mustTimbre(t, "crisp"), 999))
	if bytes.Equal(a, c) {
		t.Fatal("different seed produced identical audio")
	}
}

func mustTimbre(t *testing.T, name string) timbre {
	t.Helper()
	tb, ok := timbreFor(name)
	if !ok {
		t.Fatalf("unknown timbre %q", name)
	}
	return tb
}

// How far the backfire jumps out of the coasting bed, in dB. A gunshot reads as
// +10 dB; a burble should sit several dB below that. Stock must keep the
// original +10 dB so the baseline never silently changes.
func TestTimbrePopLevel(t *testing.T) {
	coast := func() sportState {
		return sportState{
			speedOnlyState: speedOnlyState{Valid: true, SpeedKPH: 60, RPM: 2000, Gain: .35},
			Coast:          true,
		}
	}
	levels := map[string]float64{}
	for _, name := range timbreNames() {
		tb := mustTimbre(t, name)

		bed := newSportVoiceTuned(tb, 12345)
		d := coast()
		var quiet []byte
		for i := 0; i < 20; i++ {
			quiet = append(quiet, bed.block(d)...)
		}
		// Steady bed level, taken from the last 8 blocks (past the envelope attack).
		bedPeak := peak(quiet[len(quiet)-8*dieselFrames*4:])

		pop := newSportVoiceTuned(tb, 12345)
		dp := coast()
		dp.Pop = true
		var burst []byte
		for i := 0; i < 48; i++ {
			burst = append(burst, pop.block(dp)...)
			dp.Pop = false
		}
		popPeak := peak(burst)
		if popPeak > .35 {
			t.Fatalf("%s: pop peak %.4f above ceiling", name, popPeak)
		}
		db := 20 * math.Log10(popPeak/bedPeak)
		levels[name] = db
		t.Logf("%-9s bed %.3f pop %.3f  -> %+.1f dB over the bed", name, bedPeak, popPeak, db)
	}
	if levels["stock"] < 8 {
		t.Fatalf("stock pop level %.1f dB lost its original bite", levels["stock"])
	}
	for _, name := range []string{"deep", "balanced", "crisp"} {
		if levels[name] >= levels["stock"]-2.5 {
			t.Fatalf("%s pop %.1f dB is not at least 2.5 dB tamer than stock %.1f dB", name, levels[name], levels["stock"])
		}
	}
}

// Every preset must stay inside the 0.35 peak ceiling the whole playback chain
// depends on, end in true silence, stay distinct from every other preset, and
// keep crisp as the brightest and deep as the darkest of the set.
func TestTimbreLadder(t *testing.T) {
	order := []string{"deep", "stock", "balanced", "crisp"}
	bright := map[string]float64{}
	seen := map[string][]byte{}
	for _, name := range order {
		b := render(t, name)
		if len(b) != 30*rate*4 {
			t.Fatalf("%s: %d bytes", name, len(b))
		}
		if p := peak(b); p > .35 || p < .1 {
			t.Fatalf("%s: peak %.4f outside 0.1..0.35", name, p)
		}
		// Shut down to true silence at the end, as the demo always has.
		if !bytes.Equal(b[len(b)-rate*4:], make([]byte, rate*4)) {
			t.Fatalf("%s: shutdown tail not silent", name)
		}
		var rms float64
		for j := 0; j+3 < len(b); j += 4 {
			x := float64(int16(binary.LittleEndian.Uint16(b[j:]))) / 32768
			rms += x * x
		}
		rms = math.Sqrt(rms / float64(len(b)/4))
		bright[name] = brightness(b)
		seen[name] = b
		t.Logf("%-9s brightness %.5f  rms %.4f  peak %.4f", name, bright[name], rms, peak(b))
	}
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if bytes.Equal(seen[order[i]], seen[order[j]]) {
				t.Fatalf("%s and %s render identically", order[i], order[j])
			}
		}
	}
	if bright["crisp"] <= bright["stock"] {
		t.Fatalf("crisp %.5f not brighter than stock %.5f", bright["crisp"], bright["stock"])
	}
	if bright["deep"] >= bright["crisp"] {
		t.Fatalf("deep %.5f not darker than crisp %.5f", bright["deep"], bright["crisp"])
	}
	if bright["balanced"] <= bright["deep"] {
		t.Fatalf("balanced %.5f not brighter than deep %.5f", bright["balanced"], bright["deep"])
	}
}
