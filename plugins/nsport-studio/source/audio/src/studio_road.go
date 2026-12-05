package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// Same nonblocking ALSA device as the earlier bounded speed-play road test.
// No OEM mixer writes, focus emulation, or automatic retry. An operator's
// previous validation is not a guarantee of audio priority in every state.
func (a *studio) startRoad() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx.Err() != nil || !a.configOK || !a.cfg.Road || a.cfg.Preview || a.cfg.Live || !validSettings(a.cfg) {
		return fmt.Errorf("invalid/conflicting vehicle PCM request")
	}
	if a.active {
		return fmt.Errorf("stop current session first")
	}
	if !stationary(a.s, time.Now()) {
		return fmt.Errorf("fresh stationary speed required")
	}
	if pcmStatus() != "closed" {
		return fmt.Errorf("PCM 0,0 not confirmed free")
	}
	if _, e := exec.LookPath("aplay"); e != nil {
		return e
	}
	buffer := a.cfg.BufferMS
	ctx, cancel, deadline := roadSession(a.ctx, a.cfg.Duration)
	a.active = true
	a.road = true
	a.roadEnding = false
	a.liveData = sportState{}
	a.cancel = cancel
	a.playingCfg = a.cfg
	a.deadline = deadline
	a.phase = "road"
	a.msg = fmt.Sprintf("Vehicle PCM evaluation: %ds; no OEM focus management", a.cfg.Duration)
	if a.cfg.Duration == 0 {
		a.msg = "Vehicle PCM manual stop mode; no OEM focus management"
	}
	a.job.Add(1)
	go func() {
		defer a.job.Done()
		defer cancel()
		a.mu.Lock()
		safe := a.configOK && a.cfg.Road && !a.cfg.Live && !a.cfg.Preview && stationary(a.s, time.Now())
		a.mu.Unlock()
		var err error
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if !safe || pcmStatus() != "closed" {
			err = fmt.Errorf("stationary/PCM precheck failed")
		} else {
			var renderErr error
			err = withPlayerBufferMode(ctx, func(w io.Writer) error {
				renderErr = a.roadPCM(ctx, w)
				if renderErr != nil {
					cancel()
				}
				return renderErr
			}, fmt.Sprint(buffer*1000), fmt.Sprint(buffer*1000/4), true)
			if renderErr != nil && renderErr != context.Canceled && renderErr != context.DeadlineExceeded {
				err = renderErr
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.active = false
		a.road = false
		ended := a.roadEnding
		a.roadEnding = false
		a.cancel = nil
		if a.phase == "stopping" {
			a.phase = "monitor"
		} else if a.phase != "error" {
			if err != nil && ctx.Err() != context.DeadlineExceeded && err != context.Canceled {
				a.phase = "error"
				a.msg = err.Error()
			} else {
				a.phase = "monitor"
				a.msg = "Vehicle PCM test ended; toggle OFF then ON for another test"
				if ended && err == nil && ctx.Err() == nil {
					a.msg = "Parked shutdown tail completed; PCM closed"
				}
			}
		}
		fmt.Println("N-SPORT:", a.phase, a.msg)
	}()
	return nil
}

func (a *studio) roadPCM(ctx context.Context, w io.Writer) error {
	var synth liveSynth
	// ALSA backpressure is the playback clock. Do not add a second ticker.
	lastReport := time.Now()
	var blocks int
	started := false
	endBlocks := 0
	var maxRender, maxWrite time.Duration
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.Lock()
		v, p, c, ok, ending := a.s, a.p, a.cfg, a.configOK, a.roadEnding
		a.mu.Unlock()
		now := time.Now()
		if !ok || c.Preview || c.Live || !validSettings(c) || !speedOnlyModel(v, now, .05).Valid {
			return fmt.Errorf("vehicle PCM stopped: invalid/stale speed or configuration")
		}
		event := ""
		if ending {
			if c.Road || !stationary(v, now) {
				return fmt.Errorf("shutdown safety gate changed")
			}
			if !started {
				return nil
			}
			// Keep the last audible voice and configuration during the tail.
			c = synth.cfg
			if endBlocks == 0 {
				event = "road-stop"
			}
		} else {
			if !c.Road {
				return fmt.Errorf("vehicle PCM stopped: configuration disabled")
			}
			if !started {
				event = "road-start"
			}
		}
		b, d := synth.blockEvent(c, v, p, now, event)
		if elapsed := time.Since(now); elapsed > maxRender {
			maxRender = elapsed
		}
		a.mu.Lock()
		safe := a.configOK && !a.cfg.Preview && !a.cfg.Live && speedOnlyModel(a.s, time.Now(), .05).Valid
		transition := safe && !ending && a.roadEnding && !a.cfg.Road && stationary(a.s, time.Now())
		if ending {
			safe = safe && a.roadEnding && !a.cfg.Road && stationary(a.s, time.Now())
		} else {
			safe = safe && a.cfg.Road && !a.roadEnding
		}
		a.liveData = d
		a.playingCfg = c
		a.mu.Unlock()
		if transition {
			continue
		}
		if !safe {
			return fmt.Errorf("vehicle PCM safety gate changed")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		writeStart := time.Now()
		n, e := w.Write(b)
		if elapsed := time.Since(writeStart); elapsed > maxWrite {
			maxWrite = elapsed
		}
		blocks++
		if time.Since(lastReport) >= 5*time.Second {
			fmt.Printf("N-SPORT PCM: blocks=%d span=%v max_render=%v max_write=%v speed_age=%.1fms\n", blocks, time.Since(lastReport).Round(time.Millisecond), maxRender, maxWrite, d.SampleAgeMS)
			lastReport = time.Now()
			blocks = 0
			maxRender = 0
			maxWrite = 0
		}
		if e != nil {
			return e
		}
		if n != len(b) {
			return io.ErrShortWrite
		}
		started = true
		if ending {
			endBlocks++
			if synth.voice.roadEnd <= 1e-8 {
				return nil
			}
		}
	}
}
