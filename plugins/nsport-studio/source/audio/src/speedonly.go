package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type speedOnlyState struct {
	SpeedKPH    float64   `json:"speed_kph"`
	RPM         float64   `json:"target_rpm"`
	Gain        float64   `json:"gain"`
	Valid       bool      `json:"valid"`
	SampleAgeMS float64   `json:"sample_age_ms"`
	Reason      string    `json:"reason"`
	Time        time.Time `json:"time"`
}

// Only speed determines sound. No estimated torque, pedal, or power.
func speedOnlyModel(s speedSample, now time.Time, gain float64) speedOnlyState {
	d := speedOnlyState{SpeedKPH: s.KPH, Time: now, SampleAgeMS: -1}
	if !s.At.IsZero() {
		d.SampleAgeMS = float64(now.Sub(s.At)) / float64(time.Millisecond)
	}
	if !s.Valid || s.At.IsZero() || now.Before(s.At) || now.Sub(s.At) > 3*dualInterval || math.IsNaN(s.KPH) || math.IsInf(s.KPH, 0) || s.KPH < 0 || s.KPH > 250 {
		d.Reason = "invalid/stale speed: muted " + s.Err
		return d
	}
	d.Valid = true
	d.RPM = clamp(dieselIdle+22*s.KPH, dieselIdle, 2200)
	d.Gain = clamp(gain, 0, dieselMaxGain) * (.60 + .40*clamp(s.KPH/70, 0, 1))
	d.Reason = "speed only; virtual RPM; gear/READY unknown"
	return d
}

func runSpeedOnly(mode string, seconds int, gain float64, confirmed bool, logPath string) error {
	if seconds < 5 || seconds > 90 {
		return errors.New("seconds must be 5..90")
	}
	play := mode == "speed-play"
	if play {
		if !confirmed {
			return errors.New("speed-play requires independent parked OEM audio priority validation; closed-course passenger operation only")
		}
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
		if kph > .5 {
			return errors.New("start only while stopped in P with parking brake")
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
	go speedPoll(ctx, sc)
	fmt.Fprintln(os.Stderr, "SPEED ONLY: DisplaySpeed 29721; no TripComputer requests; log:", logPath)
	stream := func(w io.Writer) error {
		e := newV6()
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		var s speedSample
		last := time.Time{}
		for ctx.Err() == nil {
			if !play {
				select {
				case <-ctx.Done():
					return nil
				case <-t.C:
				}
			}
			select {
			case s = <-sc:
			default:
			}
			now := time.Now()
			d := speedOnlyModel(s, now, gain)
			if !s.At.Equal(last) {
				if err := enc.Encode(d); err != nil {
					return err
				}
				fmt.Fprintf(os.Stderr, "speed=%.2f km/h rpm=%.0f gain=%.3f valid=%t\n", d.SpeedKPH, d.RPM, d.Gain, d.Valid)
				last = s.At
			}
			if play {
				b := e.block(d.RPM, d.Gain, d.Valid)
				n, err := w.Write(b)
				if err != nil {
					return err
				}
				if n != len(b) {
					return io.ErrShortWrite
				}
			}
		}
		return nil
	}
	if play {
		return withPlayerBufferMode(ctx, stream, "300000", "50000", true)
	}
	return stream(io.Discard)
}
