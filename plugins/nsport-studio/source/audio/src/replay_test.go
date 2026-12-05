package main

import "testing"

func TestCoast(t *testing.T) {
	v, ok, _ := mapLoad(Sample{Value: -80, Unit: "kWhPer100Km", Valid: true})
	if !ok || v != 0 {
		t.Fatal(v, ok)
	}
	if _, ok, _ := mapLoad(Sample{Value: 4, Unit: "kWhPerHour", Valid: true}); ok {
		t.Fatal("hour mode must mute")
	}
	if _, ok, _ := mapLoad(Sample{Value: 30, Unit: "kWhPer100Km", Valid: false}); ok {
		t.Fatal("invalid must mute")
	}
}
