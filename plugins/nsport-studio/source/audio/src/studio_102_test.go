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

func Test102AllVoicesAndModes(t *testing.T) {
	for p := range presets {
		for mode := 0; mode < 3; mode++ {
			c := defaults()
			c.Preset = p
			c.Style = mode
			c.Gain = 25
			c.Road = true
			c.Ignition.Random = false
			var s liveSynth
			now := time.Unix(100, 0)
			var pcm []byte
			seen := map[string]bool{}
			maxRPM := 0.
			last := int16(0)
			maxJump := 0
			render := func(event string, v float64) sportState {
				now = now.Add(50 * time.Millisecond)
				b, d := s.blockEvent(c, speedSample{KPH: v, At: now, Valid: true}, powerSample{}, now, event)
				peak, _ := lifecycleEnergy(b)
				if peak > 11469 {
					t.Fatalf("%s/%d peak %d", presets[p], mode, peak)
				}
				for j := 0; j < len(b); j += 4 {
					q := int16(binary.LittleEndian.Uint16(b[j:]))
					jump := int(math.Abs(float64(int(q) - int(last))))
					if jump > maxJump {
						maxJump = jump
					}
					last = q
				}
				pcm = append(pcm, b...)
				seen[d.IgnitionPhase] = true
				if d.SynthRPM > maxRPM {
					maxRPM = d.SynthRPM
				}
				return d
			}
			start := render("road-start", 0)
			if start.SynthRPM >= 650 || start.IgnitionPhase != "prime" {
				t.Fatal("no crank start", start)
			}
			plan := s.voice.life
			for i := 1; i < 90; i++ {
				render("", 0)
			}
			for _, phase := range []string{"prime", "crank", "catch", "flare", "settle", "running"} {
				if !seen[phase] {
					t.Fatalf("%s/%d missing %s", presets[p], mode, phase)
				}
			}
			if maxRPM < plan.peak*.85 || maxRPM > plan.peak*1.05 {
				t.Fatal("peak RPM", maxRPM, plan.peak)
			}
			startPeak := maxRPM
			for i := 0; i < 40; i++ {
				render("", float64(i))
			}
			for i := 0; i < 30; i++ {
				render("", 0)
			}
			n := int(math.Round(plan.tail * 20))
			var d sportState
			for i := 0; i < n; i++ {
				event := ""
				if i == 0 {
					event = "road-stop"
				}
				d = render(event, 0)
			}
			if d.IgnitionPhase != "off" || d.SynthRPM != 0 || binary.LittleEndian.Uint32(pcm[len(pcm)-4:]) != 0 {
				t.Fatalf("%s/%d tail not silent: %v", presets[p], mode, d.IgnitionPhase)
			}
			if !seen["shutdown"] {
				t.Fatal("missing shutdown")
			}
			if maxJump > 9000 {
				t.Fatal("abrupt sample jump", maxJump)
			}
			if dir := os.Getenv("NSPORT_RENDER_DIR"); dir != "" && (p == 1 || p == 4) {
				if err := writeWav(filepath.Join(dir, presets[p]+"-"+[]string{"comfort", "sport", "race"}[mode]+".wav"), pcm); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("%s / %d: peak virtual rpm %.0f / %.0f; startup %.2fs; tail %.2fs; max adjacent delta %d", presets[p], mode, startPeak, plan.peak, plan.total, plan.tail, maxJump)
		}
	}
}
func Test102IgnitionConfig(t *testing.T) {
	c := defaults()
	if err := json.Unmarshal([]byte(`{"preset":1,"gain":5}`), &c); err != nil || !validSettings(c) || c.Ignition != defaultIgnition() {
		t.Fatal("legacy config")
	}
	if err := json.Unmarshal([]byte(`{"ignition":{"style":3,"roughness":0,"intensity":150,"tail":150,"random":false}}`), &c); err != nil || !validSettings(c) {
		t.Fatal("new config")
	}
	p := ignitionProfile(c.roadOptions, false, .5)
	if p.mode != 2 || p.sputters != 0 || p.tail > 2 || p.peak != 3200 {
		t.Fatal(p)
	}
	c.Ignition.Intensity = 151
	if validSettings(c) {
		t.Fatal("invalid accepted")
	}
}
func Test102PreviewTelemetrySafety(t *testing.T) {
	c := defaults()
	now := time.Now()
	a := studio{cfg: c, playingCfg: c, active: true, s: speedSample{KPH: 0, At: now, Valid: true}, data: sportState{speedOnlyState: speedOnlyModel(speedSample{KPH: 0, At: now, Valid: true}, now, .05)}, liveData: sportState{speedOnlyState: speedOnlyState{SpeedKPH: 100}, SynthRPM: 3200, IgnitionPhase: "flare"}}
	s := a.snapshot()
	if s.Data.SpeedKPH != 0 || s.Data.SynthRPM != 3200 || s.Data.IgnitionPhase != "flare" {
		t.Fatal(s)
	}
	a.active = false
	s = a.snapshot()
	if s.Data.SynthRPM != 0 || s.Data.IgnitionPhase != "off" {
		t.Fatal(s)
	}
}
func Test102MotionEndsIgnition(t *testing.T) {
	c := defaults()
	c.Road = true
	var s liveSynth
	now := time.Now()
	s.blockEvent(c, speedSample{KPH: 0, At: now, Valid: true}, powerSample{}, now, "road-start")
	now = now.Add(50 * time.Millisecond)
	_, d := s.block(c, speedSample{KPH: 6, At: now, Valid: true}, powerSample{}, now)
	if s.voice.roadStart != 0 || d.IgnitionPhase != "running" {
		t.Fatal(d)
	}
}

func Test102AllProfilesWithinBounds(t *testing.T) {
	for style := 0; style < 4; style++ {
		for mode := 0; mode < 3; mode++ {
			for _, rough := range []int{0, 50, 100} {
				for _, tail := range []int{0, 100, 150} {
					o := defaultRoadOptions()
					o.Style = mode
					o.Ignition.Style = style
					o.Ignition.Roughness = rough
					o.Ignition.Tail = tail
					for _, v := range []float64{0, .5, 1} {
						p := ignitionProfile(o, true, v)
						if p.total > 3.5 || p.tail > .0+2 || p.tail <= 0 || p.catchAt <= .18 || p.flareAt <= p.catchAt || p.total <= p.flareAt || p.sputters > 5 || rough == 0 && p.sputters != 0 {
							t.Fatal(p)
						}
					}
				}
			}
		}
	}
}
func Test102PhysicalSpeedNotStaleSynthSpeed(t *testing.T) {
	c := defaults()
	now := time.Now()
	a := studio{cfg: c, playingCfg: c, active: true, road: true, s: speedSample{KPH: 12, At: now, Valid: true}, liveData: sportState{speedOnlyState: speedOnlyModel(speedSample{KPH: 0, At: now, Valid: true}, now, .05), SynthRPM: 1800, IgnitionPhase: "running"}}
	s := a.snapshot()
	if !s.Data.Valid || s.Data.SpeedKPH != 12 || s.Data.SynthRPM != 1800 {
		t.Fatal(s)
	}
}
