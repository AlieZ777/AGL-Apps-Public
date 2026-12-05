package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTuningDefaultsAndLegacy(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(`{"preset":4,"gain":5,"preview":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := readSettings(p)
	if err != nil || c.tuning != defaultTuning() {
		t.Fatal(c, err)
	}
	if err := os.WriteFile(p, []byte(`{"preset":4,"gain":5,"bass":151}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = readSettings(p); err == nil {
		t.Fatal("invalid tuning accepted")
	}
	for _, tb := range timbres {
		a := newSportVoiceTuned(tb, 42)
		b := tunedVoice(tb, defaultTuning(), 42)
		d := sportState{speedOnlyState: speedOnlyState{Valid: true, RPM: 2400, SpeedKPH: 50, Gain: .1}, Gear: 2, Accel: 2}
		for i := 0; i < 10; i++ {
			if i == 2 {
				d.Coast = true
				d.Pop = true
			}
			if i == 3 {
				d.Pop = false
				d.Shift = "down"
			}
			if i == 4 {
				d.Shift = ""
			}
			if !bytes.Equal(a.block(d), b.block(d)) {
				t.Fatal("default differs", tb.Name, i)
			}
		}
	}
}
func TestTuningChangesBoundedPCM(t *testing.T) {
	c := defaultTuning()
	c.Bass = 150
	c.Clarity = 150
	c.Pops = 150
	c.Tail = 150
	c.Turbo = 150
	c.Intake = 150
	c.GearWhine = 150
	c.Mechanical = 150
	c.Shift = 150
	a := tunedVoice(stock, c, 42)
	b := tunedVoice(stock, defaultTuning(), 42)
	d := sportState{speedOnlyState: speedOnlyState{Valid: true, RPM: 2800, SpeedKPH: 60, Gain: .1}, Gear: 3, Accel: 2}
	if bytes.Equal(a.block(d), b.block(d)) {
		t.Fatal("tuning no effect")
	}
	d.Coast = true
	d.Pop = true
	d.Rapid = true
	d.Shift = "down"
	for i := 0; i < 80; i++ {
		pcm := a.block(d)
		d.Pop = false
		d.Shift = ""
		for j := 0; j < len(pcm); j += 2 {
			if math.Abs(float64(int16(binary.LittleEndian.Uint16(pcm[j:])))) > 3277 {
				t.Fatal("peak exceeds .10")
			}
		}
	}
	if math.Abs(a.burstDuration-3.6) > 1e-9 {
		t.Fatal(a.burstDuration)
	}
	d.Valid = false
	if !bytes.Equal(a.block(d), make([]byte, dieselFrames*4)) {
		t.Fatal("stale not muted")
	}
	if a.mix != c {
		t.Fatal("reset lost tuning")
	}
}
func TestTuningWebRequest(t *testing.T) {
	// A tuned native configuration must still fail the same stationary gate.
	c := defaults()
	c.Bass = 130
	if stationary(speedSample{KPH: 2, Valid: true, At: time.Now()}, time.Now()) {
		t.Fatal("moving accepted")
	}
	if !validSettings(c) {
		t.Fatal(c)
	}
}
