package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		raw string
		ok  bool
		val float64
	}{{`{"data":{"currentValue":35.5,"unit":"kWhPer100Km"},"status":"ok"}`, true, 35.5}, {`{"data":{"currentValue":0},"status":"ok"}`, true, 0}, {`{"data":{"currentValue":8,"restrictionReason":"notAvailable"}}`, false, 0}, {`{"data":{"status":"error","currentValue":10}}`, false, 0}, {`{"data":[{"currentValue":1},{"currentValue":2}]}`, false, 0}, {`{"data":[]}`, false, 0}} {
		var v any
		json.Unmarshal([]byte(c.raw), &v)
		s, e := parse(v)
		if (e == nil) != c.ok || c.ok && math.Abs(s.Value-c.val) > 1e-9 {
			t.Errorf("%s: %+v %v", c.raw, s, e)
		}
	}
}
func TestEngine(t *testing.T) {
	e, err := load("../sounds", .22)
	if err != nil {
		t.Fatal(err)
	}
	b := e.block(100, true)
	if len(b) != chunk*4 {
		t.Fatal("length")
	}
	for _, v := range e.block(0, false) {
		if v != 0 {
			t.Fatal("invalid input not silent")
		}
	}
}
