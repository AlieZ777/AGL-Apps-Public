package main

import (
	"bytes"
	"context"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDieselModel(t *testing.T) {
	now := time.Now()
	s := speedSample{KPH: 0, Valid: true, At: now}
	p := powerSample{Sample: Sample{Value: 1.3, Unit: "kWhPerHour", Valid: true}, At: now}
	idle := dieselModel(s, p, now, .25)
	if !idle.Valid || idle.RPM != 650 || math.Abs(idle.Gain-.15) > 1e-8 {
		t.Fatal(idle)
	}
	p.Value = 80
	if d := dieselModel(s, p, now, .25); d.RPM != 650 || d.Gain != idle.Gain {
		t.Fatal("auxiliary power caused stationary rev", d)
	}
	s.KPH = 30
	p.Unit = "kWhPer100Km"
	p.Value = 80
	a := dieselModel(s, p, now, .25)
	if !a.Valid || a.PowerKW != 24 || a.RPM <= idle.RPM || a.Gain <= idle.Gain {
		t.Fatal(a)
	}
	p.Value = 10
	b := dieselModel(s, p, now, .25)
	if b.RPM >= a.RPM || b.Gain >= a.Gain {
		t.Fatal(b)
	}
	s.KPH = 80
	c := dieselModel(s, p, now, .25)
	if c.RPM <= b.RPM {
		t.Fatal(c)
	}
	p.Value = -35
	d := dieselModel(s, p, now, .25)
	if d.PowerKW != -28 || !d.Valid || d.RPM <= idle.RPM || d.Gain >= c.Gain {
		t.Fatal(d)
	}
	if dieselModel(s, p, now.Add(3*dualInterval+time.Millisecond), .25).Valid {
		t.Fatal("stale not muted")
	}
	p.Valid = false
	if dieselModel(s, p, now, .25).Valid {
		t.Fatal("invalid not muted")
	}
	p.Valid = true
	p.Unit = "unknown"
	if dieselModel(s, p, now, .25).Valid {
		t.Fatal("unknown unit accepted")
	}
	t.Logf("idle %.0f RPM, 30km/h/24kW %.0f RPM, 80km/h/coast %.0f RPM", idle.RPM, a.RPM, d.RPM)
}
func TestDieselPCM(t *testing.T) {
	e := newDiesel()
	var b []byte
	for i := 0; i < 10; i++ {
		b = e.block(650, .15, true)
	}
	if len(b) != dieselFrames*4 || rmsPCM(b) < 10 {
		t.Fatal("silent idle")
	}
	for i := 0; i < 3; i++ {
		b = e.block(2000, .25, true)
	}
	if e.rpm < 1800 || e.rpm > 2000 || rmsPCM(b) < 100 {
		t.Fatal(e.rpm, rmsPCM(b))
	}
	if !bytes.Equal(e.block(0, 0, false), make([]byte, dieselFrames*4)) {
		t.Fatal("invalid audio not zero")
	}
	a := dieselDemo(.05)
	b = dieselDemo(.25)
	if len(a) != 12*rate*4 || math.Abs(rmsPCM(b)/rmsPCM(a)-5) > .02 {
		t.Fatal(len(a), rmsPCM(b)/rmsPCM(a))
	}
	t.Logf("demo duration 12 s; RMS ratio %.3f", rmsPCM(b)/rmsPCM(a))
}

type mockDualTransport struct{}

func (mockDualTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.URL.Path {
	case "/DisplaySpeed/speeds/":
		body = `{"status":"ok","data":[{"type":"velocityPrimaryHiRes","unit":"kmPerHour","currentValue":31.7,"isDisplayActivated":true}]}`
	case root:
		body = `{"status":"ok","data":[{"consumptionType":"electric","consumptionValue":{"uri":"/TripComputer/valueIndications/4cf8459f-055a-5727-9653-e3661d0c8448"}}]}`
	default:
		body = `{"status":"ok","data":{"name":"currentConsumptionElectric","type":"currentConsumption","uri":"/TripComputer/valueIndications/4cf8459f-055a-5727-9653-e3661d0c8448","currentValue":80,"unitConsumptionElectric":"kWhPer100Km"}}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}
func TestDualFastPolling(t *testing.T) {
	old := client
	client = &http.Client{Transport: mockDualTransport{}}
	defer func() { client = old }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sc := make(chan speedSample, 1)
	pc := make(chan powerSample, 1)
	done1, done2 := make(chan struct{}), make(chan struct{})
	go func() { defer close(done1); speedPoll(ctx, sc) }()
	go func() { defer close(done2); powerPoll(ctx, pc) }()
	defer func() { cancel(); <-done1; <-done2 }()
	timeout := time.NewTimer(1500 * time.Millisecond)
	defer timeout.Stop()
	var ns, np int
	var lastS, lastP time.Time
	for ns < 5 || np < 5 {
		select {
		case s := <-sc:
			if !s.Valid || s.KPH != 31.7 {
				t.Fatal(s)
			}
			if ns > 0 && s.At.Sub(lastS) < (dualInterval-30*time.Millisecond) {
				t.Fatal("speed burst")
			}
			lastS = s.At
			ns++
		case p := <-pc:
			if !p.Valid || p.Value != 80 {
				t.Fatal(p)
			}
			if np > 0 && p.At.Sub(lastP) < (dualInterval-30*time.Millisecond) {
				t.Fatal("power burst")
			}
			lastP = p.At
			np++
		case <-timeout.C:
			t.Fatalf("too few simulated reads %d/%d", ns, np)
		}
	}
	t.Logf("mock HTTP: speed %d, power %d samples at configured target", ns, np)
}
