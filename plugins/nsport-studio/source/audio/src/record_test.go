package main

import (
	"encoding/json"
	"testing"
)

func TestObservedVehicle(t *testing.T) {
	p := "/TripComputer/valueIndications/8a303b22-6470-5457-87e7-90661e036dfe"
	var v any
	json.Unmarshal([]byte(`{"data":[{"consumptionType":"electric","consumptionValue":{"uri":"`+p+`"}}],"status":"ok"}`), &v)
	got, e := discover(v)
	if e != nil || got != p {
		t.Fatal(got, e)
	}
	json.Unmarshal([]byte(`{"data":{"currentValue":0.8,"minValue":-99.999,"maxValue":99.999,"name":"currentConsumptionElectric","type":"currentConsumption","unitConsumptionElectric":"kWhPerHour","uri":"`+p+`"},"status":"ok","timestamp":2833510}`), &v)
	s, e := strictValue(v, p)
	if e != nil || s.Value != .8 {
		t.Fatal(s, e)
	}
	if _, ok, _ := mapLoad(s); ok {
		t.Fatal("stationary unit must not render")
	}
	d := v.(map[string]any)["data"].(map[string]any)
	d["unitConsumptionElectric"] = "kWhPer100Km"
	d["currentValue"] = 35.5
	s, e = strictValue(v, p)
	l, ok, _ := mapLoad(s)
	if e != nil || !ok || l != 35.5 {
		t.Fatal(s, e, l)
	}
	d["restrictionReason"] = "notAvailable"
	if _, e = strictValue(v, p); e == nil {
		t.Fatal("restriction accepted")
	}
}
