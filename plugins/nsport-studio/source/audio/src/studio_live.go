package main

import (
	"encoding/binary"
	"time"
)

const liveBlockBytes = dieselFrames * 4

// Model and voice have their own 50 ms cadence so shift/pop events are not lost
// between the display refresh and audio frames. Reconfigure via a 50ms crossfade.
type liveSynth struct {
	cfg   settings
	voice *sportVoice
	model sportModel
}

func (s *liveSynth) block(c settings, v speedSample, p powerSample, now time.Time) ([]byte, sportState) {
	return s.blockEvent(c, v, p, now, "")
}
func (s *liveSynth) blockEvent(c settings, v speedSample, p powerSample, now time.Time, event string) ([]byte, sportState) {
	change := s.voice == nil || s.cfg.Preset != c.Preset || s.cfg.tuning != c.tuning
	old := s.voice
	oldCfg := s.cfg
	if change {
		tb, _ := timbreFor(presets[c.Preset])
		s.voice = tunedVoice(tb, c.tuning, 0)
		if old != nil && oldCfg.Preset == c.Preset {
			// Retain oscillators and active exhaust/shift envelope during parameter changes.
			fresh := s.voice
			copyVoice := *old
			copyVoice.tb, copyVoice.mix = fresh.tb, fresh.mix
			s.voice = &copyVoice
		}
		if old == nil || oldCfg.Preset != c.Preset {
			s.model = sportModel{dr: studioLine(tb.gears(), c.roadOptions)}
			if old != nil {
				s.voice.roadStart, s.voice.roadEnd, s.voice.roadEnding = old.roadStart, old.roadEnd, old.roadEnding
				s.voice.life, s.voice.lifePhase = old.life, old.lifePhase
				s.voice.lifeFade, s.voice.lifeGain, s.voice.lifePressure = old.lifeFade, old.lifeGain, old.lifePressure
				s.voice.stopRPM, s.voice.stopFade, s.voice.stopGain, s.voice.stopPressure = old.stopRPM, old.stopFade, old.stopGain, old.stopPressure
			}
		}
	}
	// Only the explicitly selected vehicle PCM session uses its configurable ceiling.
	capGain := .10
	if c.Road && !c.Preview && !c.Live {
		capGain = float64(c.GainLimit) / 100
	}
	if s.cfg.FirstShift != c.FirstShift || s.cfg.ShiftSpread != c.ShiftSpread {
		s.model.dr = studioLine(s.model.dr.Gears, c.roadOptions)
	}
	opt := smartOptions(c.roadOptions)
	s.model.dr = studioLine(s.model.dr.Gears, opt)
	s.model.options = &opt
	d := s.model.step(v, p, now, clamp(float64(c.Gain)/100, 0, capGain))
	d.policy = &opt
	d.outputCap = capGain
	if d.Valid {
		d.Gain = smartGain(c, v.KPH, capGain)
	}
	d.DemoEvent = event
	b := s.voice.block(d)
	if change && old != nil && d.Valid {
		prev := old.block(d)
		for i := 0; i < dieselFrames; i++ {
			w := float64(i+1) / dieselFrames
			for ch := 0; ch < 2; ch++ {
				j := i*4 + ch*2
				x := float64(int16(binary.LittleEndian.Uint16(prev[j:])))
				y := float64(int16(binary.LittleEndian.Uint16(b[j:])))
				binary.LittleEndian.PutUint16(b[j:], uint16(int16(clamp(x*(1-w)+y*w, -capGain*32767, capGain*32767))))
			}
		}
	}
	d.SynthRPM = s.voice.rpm
	d.IgnitionPhase = s.voice.lifePhase
	if !d.Valid {
		d.SynthRPM = 0
		d.IgnitionPhase = "off"
	}
	if s.voice.roadEnding && s.voice.roadEnd <= 1e-8 {
		d.SynthRPM = 0
		d.IgnitionPhase = "off"
	}
	s.cfg = c
	return b, d
}
