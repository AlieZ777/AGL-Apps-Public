package main

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestSpeedSchema(t *testing.T) {
	for _, tc := range []struct {
		body string
		want float64
		bad  bool
	}{
		{`{"status":"ok","data":[{"type":"velocityPrimary","unit":"kmPerHour","currentValue":31},{"type":"velocityPrimaryHiRes","unit":"kmPerHour","currentValue":31.25},{"type":"velocitySecondary","unit":"milesPerHour","currentValue":19}]}`, 31.25, false},
		{`{"status":"ok","data":[{"type":"velocityPrimary","unit":"milesPerHour","currentValue":20}]}`, 32.18688, false},
		{`{"status":"ok","data":[{"type":"velocityPrimary","unit":"kmPerHour","currentValue":0}]}`, 0, false},
		{`{"status":"ok","data":[{"type":"velocityPrimary","currentValue":25}]}`, 0, true},
		{`{"status":"ok","data":[{"type":"velocityPrimary","unit":"kmPerHour","currentValue":25,"restrictionReason":"init"}]}`, 0, true},
		{`{"status":"ok","data":[{"type":"userWarning","unit":"kmPerHour","currentValue":50}]}`, 0, true},
	} {
		var v any
		json.Unmarshal([]byte(tc.body), &v)
		got, e := parseSpeed(v)
		if (e != nil) != tc.bad || !tc.bad && math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("%s got %v %v", tc.body, got, e)
		}
	}
}
func TestDualModel(t *testing.T) {
	now := time.Now()
	s := speedSample{KPH: 60, Valid: true, At: now}
	p := powerSample{Sample: Sample{Value: 40, Unit: "kWhPer100Km", Valid: true}, At: now}
	a := model(s, p, now, .05)
	if !a.Valid || a.PowerKW != 24 {
		t.Fatal(a)
	}
	s.KPH = 100
	b := model(s, p, now, .05)
	if b.RPM <= a.RPM || b.PowerKW != 40 {
		t.Fatal(b)
	}
	p.Value = -20
	c := model(s, p, now, .05)
	if c.PowerKW != -20 || c.RPM >= b.RPM || c.Gain >= b.Gain || !c.Valid {
		t.Fatal(c)
	}
	s.KPH = 0
	if model(s, p, now, .05).Valid {
		t.Fatal("stationary")
	}
	s.KPH = 30
	if model(s, p, now.Add(3*time.Second), .05).Valid {
		t.Fatal("stale")
	}
	p.Unit = "kWhPerHour"
	p.Value = 8
	if d := model(s, p, now, .05); !d.Valid || d.PowerKW != 8 {
		t.Fatal(d)
	}
	p.Unit = "kWhPer100Km"
	p.Value = 99.999
	if !model(s, p, now, .05).Saturated {
		t.Fatal("not saturated")
	}
}
func TestDualAudio(t *testing.T) {
	e, err := load("../sounds", .05)
	if err != nil {
		t.Fatal(err)
	}
	b := e.targetBlock(2800, .03, true)
	if bytes.Equal(b, make([]byte, len(b))) {
		t.Fatal("silent")
	}
	b = e.targetBlock(0, 0, false)
	if !bytes.Equal(b, make([]byte, len(b))) {
		t.Fatal("not muted")
	}
}
