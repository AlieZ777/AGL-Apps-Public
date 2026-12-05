package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"time"
)

var valueURI = regexp.MustCompile(`^/TripComputer/valueIndications/[0-9a-fA-F-]{36}$`)

type observation struct {
	ElapsedMS int64 `json:"elapsed_ms"`
	Sample
	LoadProxy float64 `json:"load_proxy"`
	Render    bool    `json:"render"`
	Reason    string  `json:"reason,omitempty"`
	received  time.Time
}

// The HTTP endpoint is the owner's observed TripComputer resource. No credential
// impersonation, redirects, modifications, or other vehicle services are used.
func discover(v any) (string, error) {
	m, ok := v.(map[string]any)
	if !ok || m["status"] != "ok" {
		return "", errors.New("invalid resource list")
	}
	a, ok := m["data"].([]any)
	if !ok {
		return "", errors.New("missing resource list")
	}
	var paths []string
	for _, x := range a {
		r, ok := x.(map[string]any)
		if !ok || r["consumptionType"] != "electric" {
			continue
		}
		c, ok := r["consumptionValue"].(map[string]any)
		if !ok {
			continue
		}
		p, _ := c["uri"].(string)
		if valueURI.MatchString(p) {
			paths = append(paths, p)
		}
	}
	if len(paths) != 1 {
		return "", errors.New("electric resource missing or ambiguous")
	}
	return paths[0], nil
}
func strictValue(v any, path string) (Sample, error) {
	m, ok := v.(map[string]any)
	if !ok || m["status"] != "ok" {
		return Sample{}, errors.New("bad service status")
	}
	d, ok := m["data"].(map[string]any)
	if !ok || d["name"] != "currentConsumptionElectric" || d["type"] != "currentConsumption" || d["uri"] != path {
		return Sample{}, errors.New("unexpected data resource")
	}
	n, ok := d["currentValue"].(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return Sample{}, errors.New("invalid value")
	}
	u, _ := d["unitConsumptionElectric"].(string)
	if u != "kWhPerHour" && u != "kWhPer100Km" {
		return Sample{}, errors.New("unknown unit")
	}
	if r, exists := d["restrictionReason"]; exists && r != "none" && r != "noRestriction" && r != "" {
		return Sample{}, errors.New("restricted value")
	}
	if b, exists := d["valid"]; exists && b != true {
		return Sample{}, errors.New("invalid flag")
	}
	if lo, ok := d["minValue"].(float64); ok && n < lo {
		return Sample{}, errors.New("below reported range")
	}
	if hi, ok := d["maxValue"].(float64); ok && n > hi {
		return Sample{}, errors.New("above reported range")
	}
	return Sample{Value: n, Unit: u, Valid: true, Path: path}, nil
}
func mapLoad(s Sample) (float64, bool, string) {
	if !s.Valid {
		return 0, false, "invalid"
	}
	// No speed source: per-distance value is a dimensionless sound proxy only.
	// Per-hour mode could be stationary/auxiliary load: never render from it.
	if s.Unit != "kWhPer100Km" {
		return 0, false, "per-hour mode: no motion evidence"
	}
	if s.Value <= 0 {
		return 0, true, "non-positive consumption: quiet coast sound"
	}
	return clamp(s.Value, 0, 100), true, "uncalibrated consumption proxy"
}
func record(seconds int, dir, out, logPath string, gain float64) error {
	if seconds < 5 || seconds > 90 {
		return errors.New("seconds must be 5..90")
	}
	if out == logPath {
		return errors.New("output paths must differ")
	}
	engine, err := load(dir, gain)
	if err != nil {
		return err
	}
	log, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	// Do not overwrite an existing audio file.
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	f.Close()
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	updates := make(chan observation, 1)
	done := make(chan struct{})
	enc := json.NewEncoder(log)
	go func() {
		defer close(done)
		path := ""
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			o := observation{}
			var er error
			if path == "" {
				var v any
				v, er = get(root)
				if er == nil {
					path, er = discover(v)
				}
			}
			if er == nil {
				var v any
				v, er = get(path)
				if er == nil {
					o.Sample, er = strictValue(v, path)
				}
			}
			o.received = time.Now()
			o.ElapsedMS = o.received.Sub(start).Milliseconds()
			if er != nil {
				o.Reason = er.Error()
				path = ""
			} else {
				o.LoadProxy, o.Render, o.Reason = mapLoad(o.Sample)
			}
			if ctx.Err() != nil {
				return
			}
			if er := enc.Encode(o); er != nil {
				fmt.Fprintln(os.Stderr, "log write:", er)
				cancel()
				return
			}
			fmt.Printf("%6dms valid=%t value=%.2f %s proxy=%.2f render=%t %s\n", o.ElapsedMS, o.Valid, o.Value, o.Unit, o.LoadProxy, o.Render, o.Reason)
			select {
			case updates <- o:
			default:
				select {
				case <-updates:
				default:
				}
				select {
				case updates <- o:
				default:
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	var current observation
	data := make([]byte, 0, seconds*rate*4)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-ticker.C:
			select {
			case current = <-updates:
			default:
			}
			fresh := !current.received.IsZero() && time.Since(current.received) <= time.Second
			data = append(data, engine.block(current.LoadProxy, current.Render && fresh)...)
		}
	}
	cancel()
	<-done
	if err := writeWav(out, data); err != nil {
		return err
	}
	fmt.Printf("Saved %s and %s (no speaker output)\n", logPath, out)
	return nil
}
