package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const speedURL = "http://[fd53:7cb8:383:3::73]:29721/DisplaySpeed/speeds/"

// The URL is confirmed by the historical smartlight command and logs. The
// RC2 road log confirms the resource and high-resolution primary field.
func getSpeed(ctx context.Context) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, speedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	r, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("speed HTTP %d", r.StatusCode)
	}
	var v any
	err = json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&v)
	return v, err
}

// DisplaySpeed schema verified in RC2 on the target car.
// Prefer primary high resolution, then primary. Never use a limit or secondary.
func parseSpeed(v any) (float64, error) {
	m, ok := v.(map[string]any)
	if !ok || m["status"] != "ok" {
		return 0, errors.New("speed status not ok")
	}
	a, ok := m["data"].([]any)
	if !ok {
		return 0, errors.New("expected speeds resource array")
	}
	for _, kind := range []string{"velocityPrimaryHiRes", "velocityPrimary"} {
		var matches []map[string]any
		for _, x := range a {
			d, ok := x.(map[string]any)
			if !ok {
				continue
			}
			if d["type"] == kind {
				matches = append(matches, d)
			}
		}
		if len(matches) == 0 {
			continue
		}
		if len(matches) != 1 {
			return 0, errors.New("ambiguous primary speed")
		}
		d := matches[0]
		n, ok := d["currentValue"].(float64)
		if !ok {
			return 0, errors.New("speed currentValue missing")
		}
		if r, ok := d["restrictionReason"]; ok && r != "" && r != "none" && r != "noRestriction" {
			return 0, errors.New("speed restricted")
		}
		if b, ok := d["valid"]; ok && b != true {
			return 0, errors.New("speed invalid")
		}
		if b, ok := d["isDisplayActivated"]; ok && b != true {
			return 0, errors.New("speed inactive")
		}
		switch d["unit"] {
		case "kmPerHour":
		case "milesPerHour":
			n *= 1.609344
		default:
			return 0, errors.New("unknown speed unit")
		}
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 250 {
			return 0, errors.New("invalid speed range")
		}
		return n, nil
	}
	return 0, errors.New("primary speed not found; inspect dual-probe JSON")
}

type speedSample struct {
	KPH   float64
	Valid bool
	At    time.Time
	Err   string
}
type powerSample struct {
	Sample
	At  time.Time
	Err string
}
type dualState struct {
	SpeedKPH    float64   `json:"speed_kph"`
	Consumption float64   `json:"consumption"`
	Unit        string    `json:"unit"`
	PowerKW     float64   `json:"estimated_electrical_kw"`
	RPM         float64   `json:"target_rpm"`
	Gain        float64   `json:"gain"`
	Valid       bool      `json:"valid"`
	Saturated   bool      `json:"saturated"`
	Reason      string    `json:"reason"`
	Time        time.Time `json:"time"`
}

func model(s speedSample, p powerSample, now time.Time, gain float64) dualState {
	d := dualState{SpeedKPH: s.KPH, Consumption: p.Value, Unit: p.Unit, Time: now}
	fresh := func(t time.Time, max time.Duration) bool { return !t.IsZero() && now.Sub(t) >= 0 && now.Sub(t) <= max }
	if !s.Valid || !p.Valid || !fresh(s.At, 2500*time.Millisecond) || !fresh(p.At, 1250*time.Millisecond) {
		d.Reason = "missing/stale data: " + s.Err + " " + p.Err
		return d
	}
	if dt := s.At.Sub(p.At); dt > 2200*time.Millisecond || dt < -2200*time.Millisecond {
		d.Reason = "sample time mismatch"
		return d
	}
	if s.KPH < 2 {
		d.Reason = "stationary/very low speed: muted"
		return d
	}
	switch p.Unit {
	case "kWhPer100Km":
		d.PowerKW = p.Value * s.KPH / 100
	case "kWhPerHour":
		d.PowerKW = p.Value
	default:
		d.Reason = "unknown unit"
		return d
	}
	d.Saturated = math.Abs(p.Value) >= 99.9
	// Continuous virtual RPM curve, not actual engine rpm. No simulated gear jumps.
	load := clamp(d.PowerKW/80, 0, 1)
	d.RPM = clamp(800+36*s.KPH+1600*math.Sqrt(load), 800, 6800)
	d.Gain = gain * (.20 + .80*math.Sqrt(load))
	if d.PowerKW <= 0 {
		d.Gain = gain * .16
	}
	d.Valid = true
	d.Reason = "estimated electrical load, not motor shaft power"
	return d
}
func publish[T any](ctx context.Context, ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- v:
	case <-ctx.Done():
	}
}

// No catch-up bursts: wait until at least one interval from the previous start.
// On failure back off to 1s; after success return to configured interval.
var dualInterval = 150 * time.Millisecond

const dualRequestTimeout = 500 * time.Millisecond

func pollWait(ctx context.Context, start time.Time, failed bool) bool {
	return pollWaitAt(ctx, start, failed, dualInterval)
}
func pollWaitAt(ctx context.Context, start time.Time, failed bool, interval time.Duration) bool {
	if failed {
		interval = time.Second
	}
	delay := interval - time.Since(start)
	if delay < 0 {
		delay = 0
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
func speedPoll(ctx context.Context, ch chan speedSample) {
	speedPollAt(ctx, ch, dualInterval)
}
func speedPollAt(ctx context.Context, ch chan speedSample, interval time.Duration) {
	for ctx.Err() == nil {
		start := time.Now()
		q, cancel := context.WithTimeout(ctx, dualRequestTimeout)
		v, err := getSpeed(q)
		cancel()
		s := speedSample{}
		if err == nil {
			s.KPH, err = parseSpeed(v)
		}
		s.At = time.Now()
		s.Valid = err == nil
		if err != nil {
			s.Err = err.Error()
		}
		publish(ctx, ch, s)
		if !pollWaitAt(ctx, start, err != nil, interval) {
			return
		}
	}
}
func powerPoll(ctx context.Context, ch chan powerSample) {
	path := ""
	for ctx.Err() == nil {
		start := time.Now()
		p := powerSample{}
		var err error
		if path == "" {
			q, cancel := context.WithTimeout(ctx, dualRequestTimeout)
			var v any
			v, err = getContext(q, root)
			cancel()
			if err == nil {
				path, err = discover(v)
			}
		}
		if err == nil {
			q, cancel := context.WithTimeout(ctx, dualRequestTimeout)
			var v any
			v, err = getContext(q, path)
			cancel()
			if err == nil {
				p.Sample, err = strictValue(v, path)
			}
		}
		p.At = time.Now()
		if err != nil {
			p.Err = err.Error()
			path = ""
		}
		publish(ctx, ch, p)
		if !pollWait(ctx, start, err != nil) {
			return
		}
	}
}
func runDual(mode string, seconds int, dir string, gain float64, confirmed bool, logPath string, voice string) error {
	if mode == "dual-probe" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		v, err := getSpeed(ctx)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(v)
		fmt.Println("DisplaySpeed raw:", string(raw))
		s, err := parseSpeed(v)
		if err != nil {
			return err
		}
		fmt.Printf("speed_kph=%.2f\n", s)
		p, err := read()
		if err != nil {
			return err
		}
		b, _ := json.Marshal(p)
		fmt.Println("TripComputer:", string(b))
		return nil
	}
	if seconds < 5 || seconds > 90 {
		return errors.New("seconds must be 5..90")
	}
	if mode == "dual-play" && !confirmed {
		return errors.New("dual-play requires independently validated OEM audio priority at selected gain, closed-course only; no automatic audio focus")
	}
	if mode == "dual-play" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		v, err := getSpeed(ctx)
		cancel()
		if err != nil {
			return err
		}
		kph, err := parseSpeed(v)
		if err != nil {
			return err
		}
		if kph > 0.5 {
			return errors.New("start dual-play only while stopped in P with parking brake")
		}
		p, err := read()
		if err != nil || !p.Valid || (p.Unit != "kWhPerHour" && p.Unit != "kWhPer100Km") {
			return errors.New("consumption preflight failed")
		}
	}
	var e *Engine
	var diesel *Diesel
	var err error
	if mode != "dual-monitor" && voice == "diesel" {
		diesel = newDiesel()
	}
	if mode != "dual-monitor" && voice == "v8" {
		e, err = load(dir, clamp(gain, 0, .25))
		if err != nil {
			return err
		}
	}
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, time.Duration(seconds)*time.Second)
	defer cancel()
	sc := make(chan speedSample, 1)
	pc := make(chan powerSample, 1)
	go speedPoll(ctx, sc)
	go powerPoll(ctx, pc)
	stream := func(w io.Writer) error {
		interval := 100 * time.Millisecond
		if voice == "diesel" {
			interval = 50 * time.Millisecond
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		var s speedSample
		var p powerSample
		last := time.Time{}
		for {
			select {
			case <-ctx.Done():
				return nil
			default:
				// For ALSA, let its bounded pipe and device buffer pace writes.
				// For file/monitor, retain wall-clock pacing.
				if mode != "dual-play" {
					select {
					case <-ctx.Done():
						return nil
					case <-t.C:
					}
				}
				if ctx.Err() != nil {
					return nil
				}
				select {
				case s = <-sc:
				default:
				}
				select {
				case p = <-pc:
				default:
				}
				now := time.Now()
				d := model(s, p, now, clamp(gain, 0, .25))
				if voice == "diesel" {
					d = dieselModel(s, p, now, gain)
				}
				if now.Sub(last) >= 250*time.Millisecond {
					if err := enc.Encode(d); err != nil {
						return err
					}
					fmt.Fprintf(os.Stderr, "speed=%.1f km/h electrical=%.1f kW rpm=%.0f gain=%.3f valid=%t %s\n", d.SpeedKPH, d.PowerKW, d.RPM, d.Gain, d.Valid, d.Reason)
					last = now
				}
				if e != nil || diesel != nil {
					var b []byte
					if diesel != nil {
						b = diesel.block(d.RPM, d.Gain, d.Valid)
					} else {
						b = e.targetBlock(d.RPM, d.Gain, d.Valid)
					}
					n, err := w.Write(b)
					if err != nil {
						return err
					}
					if n != len(b) {
						return io.ErrShortWrite
					}
				}
			}
		}
	}
	if mode == "dual-play" {
		if voice == "diesel" {
			return withPlayerBufferMode(ctx, stream, "300000", "50000", true)
		}
		return withPlayer(ctx, stream)
	}
	if mode == "dual-monitor" {
		return stream(io.Discard)
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			os.Stdout.Close()
		case <-done:
		}
	}()
	err = stream(os.Stdout)
	if ctx.Err() != nil {
		return nil
	}
	return err
}
