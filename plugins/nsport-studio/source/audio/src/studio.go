package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed studio.html
var studioHTML string

var presets = []string{"stock", "deep", "balanced", "crisp", "n-ignition"}

type settings struct {
	tuning
	Preset  int  `json:"preset"`
	Gain    int  `json:"gain"`
	Preview bool `json:"preview"`
	Live    bool `json:"livetest"`
	Road    bool `json:"roadtest"`
	roadOptions
}

func defaults() settings {
	return settings{Preset: 4, Gain: 5, tuning: defaultTuning(), roadOptions: defaultRoadOptions()}
}
func validSettings(c settings) bool {
	return c.Preset >= 0 && c.Preset < len(presets) && c.Gain >= 1 && c.Gain <= 70 && c.tuning.valid() && c.roadOptions.valid()
}
func readSettings(p string) (settings, error) {
	c := defaults()
	f, e := os.Open(p)
	if e != nil {
		return c, e
	}
	defer f.Close()
	e = json.NewDecoder(io.LimitReader(f, 65536)).Decode(&c)
	// Legacy external flag is ignored even on preserved configurations.
	c.Live = false
	if e == nil && !validSettings(c) {
		e = fmt.Errorf("invalid preset, gain or tuning")
	}
	return c, e
}

type status struct {
	State         string      `json:"state"`
	Message       string      `json:"message"`
	Preset        string      `json:"preset"`
	Gain          int         `json:"gain"`
	Data          sportState  `json:"data"`
	PCM           string      `json:"pcm"`
	Playing       bool        `json:"playing"`
	Seconds       int         `json:"seconds"`
	Tuning        tuning      `json:"tuning"`
	Options       roadOptions `json:"options"`
	MonitorPreset string      `json:"monitor_preset"`
	Live          bool        `json:"livetest"`
	Road          bool        `json:"roadtest"`
}
type studio struct {
	mu         sync.Mutex
	ctx        context.Context
	s          speedSample
	p          powerSample
	data       sportState
	cfg        settings
	playingCfg settings
	configOK   bool
	phase, msg string
	pcm        string
	cancel     context.CancelFunc
	active     bool
	road       bool
	roadEnding bool
	liveData   sportState
	deadline   time.Time
	job        sync.WaitGroup
	token      string
}

func stationary(s speedSample, now time.Time) bool {
	return speedOnlyModel(s, now, .05).Valid && s.KPH <= .5
}
func pcmStatus() string {
	b, e := os.ReadFile("/proc/asound/card0/pcm0p/sub0/status")
	if e != nil {
		return "unavailable"
	}
	v := strings.TrimSpace(string(b))
	if v == "closed" {
		return v
	}
	if i := strings.IndexByte(v, '\n'); i >= 0 {
		v = v[:i]
	}
	return v
}
func (a *studio) snapshot() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.data
	if !speedOnlyModel(a.s, time.Now(), .05).Valid {
		d.Valid = false
	}
	left := 0
	if a.active && a.deadline.IsZero() {
		left = -1
	} else if a.active {
		left = int(time.Until(a.deadline).Seconds())
		if left < 0 {
			left = 0
		}
	}
	c := a.cfg
	if a.active {
		c = a.playingCfg
	}
	if a.road {
		d = a.liveData
		if !speedOnlyModel(a.s, time.Now(), .05).Valid {
			d.Valid = false
		}
	}
	if a.active && !a.road {
		d.SynthRPM = a.liveData.SynthRPM
		d.IgnitionPhase = a.liveData.IgnitionPhase
	}
	physical := speedOnlyModel(a.s, time.Now(), .05)
	d.SpeedKPH, d.SampleAgeMS = physical.SpeedKPH, physical.SampleAgeMS
	d.Valid = d.Valid && physical.Valid
	if !a.active || !d.Valid {
		d.SynthRPM = 0
		d.IgnitionPhase = "off"
	}
	return status{State: a.phase, Message: a.msg, Preset: presets[c.Preset], Gain: c.Gain, Data: d, PCM: a.pcm, Playing: a.active, Seconds: left, Tuning: c.tuning, Options: c.roadOptions, MonitorPreset: presets[a.cfg.Preset], Road: a.road}
}
func (a *studio) stop(reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.msg = reason
		a.phase = "stopping"
		a.cancel()
	}
}
func (a *studio) start(c settings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx.Err() != nil {
		return fmt.Errorf("controller stopping")
	}
	if !a.configOK {
		return fmt.Errorf("configuration not valid")
	}
	if a.active || a.cfg.Live || a.cfg.Road {
		return fmt.Errorf("stop current session first")
	}
	if !validSettings(c) {
		return fmt.Errorf("invalid settings")
	}
	if !stationary(a.s, time.Now()) {
		return fmt.Errorf("fresh stationary speed required")
	}
	if pcmStatus() != "closed" {
		return fmt.Errorf("PCM 0,0 not confirmed free; no playback")
	}
	if _, e := exec.LookPath("aplay"); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(a.ctx, 34*time.Second)
	a.active = true
	a.liveData = sportState{}
	a.playingCfg = c
	a.cancel = cancel
	a.deadline = time.Now().Add(34 * time.Second)
	a.phase = "preview"
	a.msg = "Parked interactive preview: check sound and OEM alerts"
	a.job.Add(1)
	go func() {
		defer a.job.Done()
		defer cancel()
		var e error
		// The script is synthetic; the actual speed is only a safety gate.
		// Recheck just before opening the established parked PCM device.
		a.mu.Lock()
		safe := stationary(a.s, time.Now()) && a.configOK
		a.mu.Unlock()
		if ctx.Err() != nil {
			e = ctx.Err()
		} else if !safe || pcmStatus() != "closed" {
			e = fmt.Errorf("stationary/PCM check failed before playback")
		} else {
			var renderErr error
			e = withPlayerBufferMode(ctx, func(w io.Writer) error {
				renderErr = a.parkedInteractive(ctx, w)
				if renderErr != nil {
					cancel()
				}
				return renderErr
			}, "300000", "50000", true)
			if renderErr != nil && renderErr != context.Canceled && renderErr != context.DeadlineExceeded {
				e = renderErr
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.active = false
		a.cancel = nil
		if a.phase == "stopping" {
			a.phase = "monitor"
		} else if a.phase == "error" {
			// Preserve configuration error reported by the supervisor.
		} else if e != nil {
			a.phase = "error"
			a.msg = e.Error()
		} else if ctx.Err() != nil {
			a.phase = "monitor"
			a.msg = "Preview timed out/stopped"
		} else {
			a.phase = "monitor"
			a.msg = "Preview ended; PCM delivered does not prove audible output"
		}
		fmt.Println("N-SPORT:", a.phase, a.msg)
	}()
	return nil
}
func (a *studio) configure(c settings, trigger bool) {
	a.mu.Lock()
	c.Live = false
	old := a.cfg
	isRoad := a.road
	trigger = trigger && a.configOK
	a.configOK = true
	a.cfg = c
	// Only a deliberate OFF while stationary can request an audible tail.
	// Set the flag atomically with the config update; a blocked PCM writer
	// is still bounded by the independent cancellation watchdog.
	ending := isRoad && a.active && (old.Road || a.roadEnding) && a.phase != "stopping" && a.phase != "error" && !c.Road && !c.Preview && !c.Live && validSettings(c) && stationary(a.s, time.Now()) && a.cancel != nil
	wasEnding := a.roadEnding
	if ending && !wasEnding {
		a.roadEnding = true
		a.phase = "shutdown"
		a.msg = "Parked shutdown tail; PCM will close automatically"
		cancel := a.cancel
		time.AfterFunc(2500*time.Millisecond, cancel)
	}
	a.mu.Unlock()
	if (c.Preview && c.Live) || (c.Road && (c.Preview || c.Live)) {
		a.stop("Conflicting modes: disable both first")
		a.mu.Lock()
		a.msg = "Conflicting modes: disable both first"
		a.mu.Unlock()
		return
	}
	if isRoad {
		if ending {
			return
		}
		if !c.Road || c.Preview || c.Live || wasEnding {
			a.stop("Vehicle PCM test disabled")
		}
		return
	}
	if !c.Preview && old.Preview {
		a.stop("Preview disabled")
	}
	// While parked, update the current voice at the next audio block instead
	// of stopping playback. No automatic start on tuning-only changes.
	if old.Preset != c.Preset || old.Gain != c.Gain || old.tuning != c.tuning || old.roadOptions != c.roadOptions {
		a.mu.Lock()
		if a.active && a.phase == "preview" {
			a.playingCfg = c
		}
		a.mu.Unlock()
	}
	if trigger && !old.Road && c.Road {
		if e := a.startRoad(); e != nil {
			a.mu.Lock()
			a.msg = e.Error()
			a.phase = "error"
			a.mu.Unlock()
		}
		return
	}
	if trigger && !old.Preview && c.Preview {
		if e := a.start(c); e != nil {
			a.mu.Lock()
			a.phase = "error"
			a.msg = e.Error()
			a.mu.Unlock()
			fmt.Println("N-SPORT:", e)
		}
	}
}
func (a *studio) run(config string) {
	sc := make(chan speedSample, 1)
	pc := make(chan powerSample, 1)
	go speedPollAt(a.ctx, sc, 75*time.Millisecond)
	go powerPoll(a.ctx, pc)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var model sportModel
	lastPreset := -1
	lastConfig := time.Time{}
	for {
		select {
		case <-a.ctx.Done():
			a.stop("Controller stopping")
			a.job.Wait()
			return
		case s := <-sc:
			a.mu.Lock()
			a.s = s
			a.mu.Unlock()
		case p := <-pc:
			a.mu.Lock()
			a.p = p
			a.mu.Unlock()
		case now := <-tick.C:
			if now.Sub(lastConfig) >= 250*time.Millisecond {
				lastConfig = now
				if c, e := readSettings(config); e == nil {
					a.configure(c, true)
				} else {
					a.stop("Configuration unreadable")
					a.mu.Lock()
					a.configOK = false
					a.phase = "error"
					a.msg = "Config: " + e.Error()
					a.mu.Unlock()
				}
			}
			a.mu.Lock()
			c := a.cfg
			if c.Preset != lastPreset {
				tb, _ := timbreFor(presets[c.Preset])
				model = sportModel{dr: studioLine(tb.gears(), c.roadOptions), options: &c.roadOptions}
				lastPreset = c.Preset
			}
			if model.options == nil || model.options.FirstShift != c.FirstShift || model.options.ShiftSpread != c.ShiftSpread {
				model.dr = studioLine(model.dr.Gears, c.roadOptions)
			}
			opt := smartOptions(c.roadOptions)
			model.dr = studioLine(model.dr.Gears, opt)
			model.options = &opt
			a.data = model.step(a.s, a.p, now, float64(c.Gain)/100)
			a.pcm = pcmStatus()
			if a.active && a.road && (!a.configOK || !speedOnlyModel(a.s, time.Now(), .05).Valid || (a.roadEnding && !stationary(a.s, time.Now()))) && a.cancel != nil {
				a.phase = "stopping"
				a.msg = "Invalid/stale speed: vehicle PCM cancelled"
				a.cancel()
			}
			if a.active && !a.road && !stationary(a.s, time.Now()) && a.cancel != nil {
				a.phase = "stopping"
				a.msg = "Speed moving/invalid: preview cancelled"
				a.cancel()
			}
			a.mu.Unlock()
		}
	}
}
func (a *studio) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, strings.ReplaceAll(studioHTML, "__TOKEN__", a.token))
	})
	m.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(a.snapshot())
	})
	// External PCM streaming removed from the deployed controller.
	m.HandleFunc("/audio-status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("X-NSPORT-Token") != a.token {
			http.Error(w, "forbidden", 403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(audioDiagnosis(ctx))
	})
	m.HandleFunc("/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("X-NSPORT-Token") != a.token {
			w.WriteHeader(403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		var q struct {
			tuning
			Action  string `json:"action"`
			Confirm bool   `json:"confirm"`
			Preset  int    `json:"preset"`
			Gain    int    `json:"gain"`
		}
		q.tuning = defaultTuning()
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if q.Action == "stop" {
			a.stop("Manual stop")
		} else if q.Action == "preview" && q.Confirm {
			a.mu.Lock()
			opt := a.cfg.roadOptions
			a.mu.Unlock()
			if e := a.start(settings{Preset: q.Preset, Gain: q.Gain, tuning: q.tuning, roadOptions: opt}); e != nil {
				http.Error(w, e.Error(), 409)
				return
			}
		} else {
			http.Error(w, "explicit parked confirmation required", 400)
			return
		}
		w.WriteHeader(204)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if host != "127.0.0.1:18765" && host != "localhost:18765" {
			http.Error(w, "loopback host only", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		m.ServeHTTP(w, r)
	})
}
func controller() error {
	config := os.Getenv("PLUGIN_CONFIG")
	if config == "" {
		config = filepath.Join(os.Getenv("PLUGIN_DIR"), "config.json")
	}
	c, e := readSettings(config)
	if e != nil {
		return e
	}
	tmp := os.Getenv("PLUGIN_TMP_DIR")
	if tmp == "" || !filepath.IsAbs(tmp) {
		return fmt.Errorf("PLUGIN_TMP_DIR required")
	}
	if e = os.MkdirAll(tmp, 0700); e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	token := make([]byte, 24)
	if _, e = rand.Read(token); e != nil {
		return e
	}
	a := &studio{ctx: ctx, cfg: c, configOK: true, phase: "monitor", msg: "Silent monitor; saved playback requests ignored at startup", token: hex.EncodeToString(token)}
	l, e := net.Listen("tcp4", "127.0.0.1:18765")
	if e != nil {
		return e
	}
	defer l.Close()
	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second}
	go srv.Serve(l)
	defer srv.Close()
	ready := filepath.Join(tmp, "ready")
	if e = os.WriteFile(ready, []byte("READY\n"), 0600); e != nil {
		return e
	}
	defer os.Remove(ready)
	fmt.Println("N-SPORT STUDIO 0.8.1 silent monitor; local UI :18765; preset", presets[c.Preset], "gain", strconv.Itoa(c.Gain))
	a.run(config)
	return nil
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--audio-diagnose" {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		json.NewEncoder(os.Stdout).Encode(audioDiagnosis(ctx))
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--controller" {
		if e := controller(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	engineMain()
}
