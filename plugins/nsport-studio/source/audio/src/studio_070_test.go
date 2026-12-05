package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func Test070MigrationAndRange(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"preset":0,"gain":35,"roadtest":true,"livetest":true}`), 0600)
	c, e := readSettings(p)
	if e != nil || c.Live || c.Duration != 180 || c.GainLimit != 35 || c.RegenStart != 20 || c.RegenStrong != 80 || c.FirstShift != 35 {
		t.Fatal(c, e)
	}
	c.Duration = 601
	if validSettings(c) {
		t.Fatal("unbounded duration")
	}
	c.Duration = 600
	c.GainLimit = 71
	if validSettings(c) {
		t.Fatal("unbounded gain")
	}
	c.GainLimit = 70
	c.RegenStrong = 100
	if validSettings(c) {
		t.Fatal("out of range threshold")
	}
	c.RegenStrong = 99
	c.PopCount = 20
	if !validSettings(c) {
		t.Fatal("valid settings rejected")
	}
	b, _ := json.Marshal(c)
	os.WriteFile(p, b, 0600)
	d, e := readSettings(p)
	if e != nil || d != c {
		t.Fatal(d, e)
	}
}
func Test070RegenThresholds(t *testing.T) {
	c := defaults()
	c.RegenStart = 80
	c.RegenStrong = 99
	c.PopCooldown = 5
	c.PopMinRPM = 650
	m := sportModel{dr: studioLine(6, c.roadOptions), options: &c.roadOptions}
	now := time.Now()
	step := func(v float64, unit string, dt time.Duration) sportState {
		now = now.Add(dt)
		return m.step(speedSample{KPH: 50, At: now, Valid: true}, powerSample{Sample: Sample{Value: v, Unit: unit, Valid: true}, At: now}, now, .1)
	}
	for _, v := range []float64{99, 0, -79.9} {
		d := step(v, "kWhPerHour", time.Second)
		if d.Pop {
			t.Fatal("false trigger", v, d)
		}
	}
	d := step(-80, "kWhPerHour", time.Second)
	if !d.Pop || d.Regen != 80 || !d.RegenValid || d.PopStrength >= 1 {
		t.Fatal("80", d)
	}
	for i := 0; i < 10; i++ {
		if step(-85, "kWhPerHour", time.Second).Pop {
			t.Fatal("repeated firing")
		}
	}
	d = step(-99, "kWhPerHour", time.Second)
	if !d.Pop || d.Regen != 99 || d.PopStrength != 1 {
		t.Fatal("99", d)
	}
	d = step(-99.9, "kWhPerHour", time.Second)
	if d.Pop || d.Regen != 99 {
		t.Fatal("cap", d)
	}
	d = step(-99, "kWhPer100Km", time.Second)
	if d.Pop || d.RegenValid {
		t.Fatal("wrong unit", d)
	}
	// The power source must not modify RPM, gear or ordinary gain.
	now = now.Add(time.Second)
	v := speedSample{KPH: 45, At: now, Valid: true}
	p := powerSample{Sample: Sample{Value: 99, Unit: "kWhPerHour", Valid: true}, At: now}
	m1 := sportModel{dr: studioLine(6, c.roadOptions), options: &c.roadOptions}
	m2 := m1
	a := m1.step(v, p, now, .1)
	p.Value = -99
	b := m2.step(v, p, now, .1)
	if a.RPM != b.RPM || a.Gear != b.Gear || a.Gain != b.Gain {
		t.Fatal(a, b)
	}
}
func Test070ShiftAndEnvelope(t *testing.T) {
	for _, gears := range []int{6, 8} {
		c := defaults()
		m := sportModel{dr: studioLine(gears, c.roadOptions), options: &c.roadOptions}
		n := time.Now()
		for _, v := range []float64{0, 5, 10, 20, 34, 34.9, 35, 36, 50} {
			n = n.Add(150 * time.Millisecond)
			d := m.step(speedSample{KPH: v, Valid: true, At: n}, powerSample{}, n, .1)
			if v < 35 && d.Gear != 1 {
				t.Fatal("early upshift", gears, v, d)
			}
			if v == 35 && (d.Shift != "up" || d.Gear != 2) {
				t.Fatal("missing shift", gears, v, d)
			}
		}
	}
	c := defaults()
	c.PopCount = 20
	c.PopTime = 50
	c.PopRandom = 0
	c.PopChance = 100
	c.PopDepth = 200
	tb, _ := timbreFor("stock")
	v := tunedVoice(tb, c.tuning, 1)
	d := sportState{policy: &c.roadOptions, PopStrength: 1}
	v.regenBurst(d)
	if v.count != 20 || v.burstDuration != 5 {
		t.Fatal(v.count, v.burstDuration)
	}
	for i := 0; i < v.count; i++ {
		if v.pulses[i].hz < 35 || v.pulses[i].on+v.pulses[i].tail > 5 || i > 0 && v.pulses[i].on <= v.pulses[i-1].on {
			t.Fatal(v.pulses[i])
		}
	}
	c.PopChance = 0
	v.popTime = 0
	v.regenBurst(d)
	if v.popTime != 0 {
		t.Fatal("zero chance fired")
	}
}
func Test070GainCeiling(t *testing.T) {
	for _, tc := range []struct {
		road  bool
		limit int
		want  float64
	}{{true, 35, .35}, {true, 70, .70}, {true, 20, .20}, {false, 70, .10}} {
		c := defaults()
		c.Preset = 0
		c.Road = tc.road
		c.GainLimit = tc.limit
		c.Gain = 70
		var m liveSynth
		n := time.Now()
		max := 0.
		for i := 0; i < 30; i++ {
			n = n.Add(50 * time.Millisecond)
			b, d := m.block(c, speedSample{KPH: 75, Valid: true, At: n}, powerSample{}, n)
			if !d.Valid {
				t.Fatal(d)
			}
			for j := 0; j < len(b); j += 2 {
				v := math.Abs(float64(int16(binary.LittleEndian.Uint16(b[j:])))) / 32767
				if v > max {
					max = v
				}
			}
		}
		if max > tc.want+1e-5 || max < tc.want*.7 {
			t.Fatal(tc, max)
		}
	}
}
func Benchmark070Render(b *testing.B) {
	c := defaults()
	c.Road = true
	c.Gain = 35
	c.PopCount = 20
	c.PopTime = 50
	c.PopCooldown = 5
	var synth liveSynth
	n := time.Now()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n = n.Add(50 * time.Millisecond)
		kw := 15.
		if i%160 > 40 {
			kw = -99
		}
		synth.block(c, speedSample{KPH: 70, At: n, Valid: true}, powerSample{Sample: Sample{Value: kw, Unit: "kWhPerHour", Valid: true}, At: n}, n)
	}
}
