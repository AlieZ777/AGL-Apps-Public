//go:build !windows

// This file talks to ALSA through Linux-specific syscalls (SYS_FCNTL,
// F_SETPIPE_SZ), so it is excluded on Windows. player_other.go supplies a
// stub there that refuses playback; the linux/arm64 target build is unchanged.

package main

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// pollLive reads only the validated electric-consumption resource. It does not
// request audio focus, send vehicle commands, or modify any system settings.
func pollLive(ctx context.Context, updates chan observation) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	path := ""
	for {
		if ctx.Err() != nil {
			return
		}
		o := observation{}
		var err error
		if path == "" {
			var v any
			v, err = get(root)
			if err == nil {
				path, err = discover(v)
			}
		}
		if err == nil {
			var v any
			v, err = get(path)
			if err == nil {
				o.Sample, err = strictValue(v, path)
			}
		}
		o.received = time.Now()
		if err != nil {
			path = ""
			o.Reason = err.Error()
		} else {
			o.LoadProxy, o.Render, o.Reason = mapLoad(o.Sample)
		}
		if ctx.Err() != nil {
			return
		}
		select {
		case <-updates:
		default:
		}
		select {
		case updates <- o:
		case <-ctx.Done():
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func renderFresh(e *Engine, o observation, now time.Time) []byte {
	fresh := !o.received.IsZero() && now.Sub(o.received) >= 0 && now.Sub(o.received) <= time.Second
	return e.block(o.LoadProxy, o.Valid && o.Render && fresh)
}

// Run a continuous, paced raw PCM stream. On missed deadlines we don't queue
// catch-up audio; stale inputs are rendered as silence. Only one writer exists.
func livePCM(ctx context.Context, e *Engine, updates <-chan observation, w io.Writer) error {
	return livePCMMode(ctx, e, updates, w, false)
}
func livePCMMode(ctx context.Context, e *Engine, updates <-chan observation, w io.Writer, speaker bool) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var o observation
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			if !speaker {
				select {
				case <-ctx.Done():
					return nil
				case <-ticker.C:
				}
			}
			if ctx.Err() != nil {
				return nil
			}
			select {
			case o = <-updates:
			default:
			}
			b := renderFresh(e, o, time.Now())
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

// ALSA preview/controlled validation only. No automatic device discovery,
// mixer changes, service restart, priority override or fallback device.
func withPlayer(ctx context.Context, fn func(io.Writer) error) error {
	return withPlayerBuffer(ctx, fn, "300000", "50000")
}
func withPlayerBuffer(ctx context.Context, fn func(io.Writer) error, buffer, period string) error {
	return withPlayerBufferMode(ctx, fn, buffer, period, false)
}
func withPlayerBufferMode(ctx context.Context, fn func(io.Writer) error, buffer, period string, lowQueue bool) error {
	p, err := exec.LookPath("aplay")
	if err != nil {
		return fmt.Errorf("aplay unavailable: %w", err)
	}
	cmd := exec.CommandContext(ctx, p, "-N", "-q", "-D", "plughw:0,0", "-t", "raw", "-f", "S16_LE", "-c", "2", "-r", "44100", "-B", buffer, "-F", period)
	cmd.Stderr = os.Stderr
	started := time.Now()
	fmt.Fprintln(os.Stderr, "ALSA start:", cmd.Args)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if lowQueue {
		if f, ok := in.(*os.File); ok {
			_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_SETPIPE_SZ, 8192)
			size, _, _ := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETPIPE_SZ, 0)
			fmt.Fprintf(os.Stderr, "PCM pipe capacity=%d bytes, resize=%v\n", size, errno)
		}
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	// A blocked write cannot leave the process running after cancellation.
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			in.Close()
		case <-done:
		}
	}()
	cw := &countWriter{w: in}
	er := fn(cw)
	close(done)
	in.Close()
	wait := cmd.Wait()
	fmt.Fprintf(os.Stderr, "ALSA end: sent=%d bytes (%.2fs PCM), elapsed=%v, player=%v, context=%v\n", cw.n, float64(cw.n)/(rate*4), time.Since(started).Round(time.Millisecond), wait, ctx.Err())
	if ctx.Err() != nil {
		if cw.n == 0 {
			return fmt.Errorf("no PCM delivered: %w", ctx.Err())
		}
		return nil
	}
	if er != nil {
		return fmt.Errorf("PCM output stopped: %w", er)
	}
	if wait != nil {
		return fmt.Errorf("ALSA playback stopped: %w", wait)
	}
	return nil
}
func runLive(seconds int, dir string, gain float64, play, confirmed bool) error {
	if seconds < 5 || seconds > 90 {
		return errors.New("live seconds must be 5..90")
	}
	if play && !confirmed {
		return errors.New("play requires -audio-route-verified after stationary audio-priority validation; no focus management implemented")
	}
	e, err := load(dir, clamp(gain, 0, .25))
	if err != nil {
		return err
	}
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, time.Duration(seconds)*time.Second)
	defer cancel()
	updates := make(chan observation, 1)
	go pollLive(ctx, updates)
	fmt.Fprintln(os.Stderr, "Live 44100Hz S16_LE stereo; no OEM audio-focus control; invalid/stale/per-hour input muted")
	if play {
		return withPlayer(ctx, func(w io.Writer) error { return livePCMMode(ctx, e, updates, w, true) })
	}
	// Stdout contains only PCM. A downstream authorized media sink can consume it.
	// Close the stream on cancellation even when the downstream reader is blocked.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			os.Stdout.Close()
		case <-done:
		}
	}()
	er := livePCM(ctx, e, updates, os.Stdout)
	if ctx.Err() != nil {
		return nil
	}
	return er
}
func parkedPreview(dir string, gain float64, confirmed bool) error {
	if !confirmed {
		return errors.New("preview requires -parked (confirm vehicle is parked)")
	}
	e, err := load(dir, clamp(gain, 0, .25))
	if err != nil {
		return err
	}
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, 12*time.Second)
	defer cancel()
	fmt.Fprintln(os.Stderr, "Stationary preview: 10 seconds synthetic input; no vehicle commands")
	return withPlayer(ctx, func(w io.Writer) error {
		for i := 0; i < 100; i++ {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			v := float64(i) * 2
			if i > 50 {
				v = float64(100-i) * 2
			}
			b := e.block(v, i >= 5 && i < 95)
			n, err := w.Write(b)
			if err != nil {
				return err
			}
			if n != len(b) {
				return io.ErrShortWrite
			}
		}
		return nil
	})
}

func parkedDiesel(gain float64, confirmed bool) error {
	if !confirmed {
		return errors.New("preview requires -parked (P, parking brake)")
	}
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, 15*time.Second)
	defer cancel()
	fmt.Fprintln(os.Stderr, "Stationary diesel preview: 12s synthetic idle/acceleration/coast; no vehicle commands")
	pcm := dieselDemo(clamp(gain, 0, dieselMaxGain))
	fmt.Fprintf(os.Stderr, "Diesel PCM: %d bytes, RMS=%.1f/32768\n", len(pcm), pcmRMS(pcm))
	return withPlayer(ctx, func(w io.Writer) error {
		for i := 0; i < len(pcm); i += dieselFrames * 4 {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			n, err := w.Write(pcm[i : i+dieselFrames*4])
			if err != nil {
				return err
			}
			if n != dieselFrames*4 {
				return io.ErrShortWrite
			}
		}
		return nil
	})
}

func parkedV6(gain float64, confirmed bool) error {
	if !confirmed {
		return errors.New("preview requires -parked (P, parking brake)")
	}
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, 15*time.Second)
	defer cancel()
	fmt.Fprintln(os.Stderr, "Stationary V6 preview: 12s synthetic idle/acceleration/coast; no vehicle commands")
	pcm := v6Demo(clamp(gain, 0, dieselMaxGain))
	fmt.Fprintf(os.Stderr, "V6 PCM: %d bytes, RMS=%.1f/32768\n", len(pcm), pcmRMS(pcm))
	return withPlayer(ctx, func(w io.Writer) error {
		for i := 0; i < len(pcm); i += dieselFrames * 4 {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			n, err := w.Write(pcm[i : i+dieselFrames*4])
			if err != nil {
				return err
			}
			if n != dieselFrames*4 {
				return io.ErrShortWrite
			}
		}
		return nil
	})
}

// Reference PCM is an existing RC3 V8 sample, embedded for parked A/B diagnostics.
//
//go:embed reference.pcm
var referencePCM []byte

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(b []byte) (int, error) {
	n, e := c.w.Write(b)
	c.n += int64(n)
	return n, e
}
func pcmRMS(b []byte) float64 {
	if len(b) < 2 {
		return 0
	}
	var sum float64
	for i := 0; i+1 < len(b); i += 2 {
		x := float64(int16(binary.LittleEndian.Uint16(b[i:])))
		sum += x * x
	}
	return math.Sqrt(sum / float64(len(b)/2))
}
func parkedAudioCheck(gain float64, confirmed bool) error {
	if !confirmed {
		return errors.New("audio-check requires -parked (P, parking brake)")
	}
	gain = clamp(gain, 0, dieselMaxGain)
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(sig, 24*time.Second)
	defer cancel()
	ref := make([]byte, len(referencePCM))
	for i := 0; i < len(ref); i += 2 {
		x := float64(int16(binary.LittleEndian.Uint16(referencePCM[i:])))
		fade := math.Min(1, math.Min(float64(i)/17640, float64(len(ref)-i)/17640))
		binary.LittleEndian.PutUint16(ref[i:], uint16(int16(x*gain*fade)))
	}
	diesel := dieselDemo(gain)
	fmt.Fprintf(os.Stderr, "A/B: 2s RC3 V8 reference (RMS %.1f), 1s silence, 12s diesel (RMS %.1f); same ALSA stream\n", pcmRMS(ref), pcmRMS(diesel))
	pcm := append(append(ref, make([]byte, rate*4)...), diesel...)
	return withPlayer(ctx, func(w io.Writer) error {
		for i := 0; i < len(pcm); i += chunk * 4 {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			end := i + chunk*4
			if end > len(pcm) {
				end = len(pcm)
			}
			n, e := w.Write(pcm[i:end])
			if e != nil {
				return e
			}
			if n != end-i {
				return io.ErrShortWrite
			}
		}
		return nil
	})
}
