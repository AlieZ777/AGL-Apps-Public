package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const base = "http://[fd53:7cb8:383:3::73]:29720"
const root = "/TripComputer/currentConsumptions/"
const rate = 44100
const chunk = 4410

var client = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type Sample struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
	Valid bool    `json:"valid"`
	Path  string  `json:"path"`
}

func get(path string) (any, error) { return getContext(context.Background(), path) }
func getContext(ctx context.Context, path string) (any, error) {
	u, e := url.Parse(path)
	if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/TripComputer/") || strings.Contains(u.Path, "..") {
		return nil, errors.New("unexpected resource path")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", "application/json")
	r, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	var v any
	e = json.NewDecoder(io.LimitReader(r.Body, 1024*1024)).Decode(&v)
	return v, e
}
func visit(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		fn(x)
		for _, y := range x {
			visit(y, fn)
		}
	case []any:
		for _, y := range x {
			visit(y, fn)
		}
	}
}
func parse(v any) (Sample, error) {
	var found []Sample
	bad := false
	visit(v, func(m map[string]any) {
		if st, ok := m["status"].(string); ok && strings.EqualFold(st, "error") {
			bad = true
		}
		if n, ok := m["currentValue"].(float64); ok {
			u, _ := m["unit"].(string)
			if u == "" {
				u, _ = m["unitConsumptionElectric"].(string)
			}
			valid := true
			if r, ok := m["restrictionReason"].(string); ok && r != "" && !strings.EqualFold(r, "none") && !strings.EqualFold(r, "noRestriction") {
				valid = false
			}
			if b, ok := m["valid"].(bool); ok && !b {
				valid = false
			}
			found = append(found, Sample{Value: n, Unit: u, Valid: valid})
		}
	})
	if bad || len(found) != 1 || !found[0].Valid {
		return Sample{}, errors.New("missing, ambiguous or restricted value")
	}
	return found[0], nil
}
func read() (Sample, error) {
	v, e := get(root)
	if e != nil {
		return Sample{}, e
	}
	var paths = map[string]bool{}
	visit(v, func(m map[string]any) {
		if x, ok := m["consumptionValue"].(map[string]any); ok {
			if p, ok := x["uri"].(string); ok {
				paths[p] = true
			}
		}
	})
	if len(paths) == 0 {
		return parse(v)
	}
	if len(paths) != 1 {
		return Sample{}, errors.New("multiple consumption resources; no automatic selection")
	}
	for p := range paths {
		x, e := get(p)
		if e != nil {
			return Sample{}, e
		}
		s, e := parse(x)
		s.Path = p
		return s, e
	}
	return Sample{}, errors.New("no resource")
}

type Engine struct {
	wav                    [16][]float64
	pos                    int
	level, gain, amplitude float64
}

func load(dir string, gain float64) (*Engine, error) {
	e := &Engine{gain: gain}
	for i := 0; i < 16; i++ {
		p := filepath.Join(dir, fmt.Sprintf("v8_%d.wav", 800+400*i))
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
			return nil, fmt.Errorf("bad wav %s", p)
		}
		var data []byte
		fmtOK := false
		for j := 12; j+8 <= len(b); {
			n := int(binary.LittleEndian.Uint32(b[j+4 : j+8]))
			if n > len(b)-j-8 {
				return nil, errors.New("invalid wav chunk")
			}
			d := b[j+8 : j+8+n]
			switch string(b[j : j+4]) {
			case "fmt ":
				fmtOK = len(d) >= 16 && binary.LittleEndian.Uint16(d) == 1 && binary.LittleEndian.Uint16(d[2:]) == 2 && binary.LittleEndian.Uint32(d[4:]) == rate && binary.LittleEndian.Uint16(d[14:]) == 16
			case "data":
				data = d
			}
			j += 8 + n + (n % 2)
		}
		if !fmtOK || len(data) != rate*2*2*2 {
			return nil, fmt.Errorf("unexpected WAV format: %s", p)
		}
		for j := 0; j < len(data); j += 2 {
			e.wav[i] = append(e.wav[i], float64(int16(binary.LittleEndian.Uint16(data[j:])))/32768)
		}
	}
	return e, nil
}
func clamp(x, a, b float64) float64 { return math.Max(a, math.Min(b, x)) }

// The raw mapping reproduces the friend's 0..100 scale; it is not a calibrated power reading.
// Motion gate: invalid, stale or per-hour input is immediately silent.
// A negative proxy means a low-level coast sound, not measured regeneration power.
func (e *Engine) block(v float64, valid bool) []byte {
	target := 1.0 + 12.0*math.Pow(clamp(v, 0, 100)/100, 0.78)
	g := e.gain * (0.30 + 0.70*math.Sqrt(clamp(v, 0, 100)/100))
	if v <= 0 {
		target = 1
		g = e.gain * 0.18
	}
	return e.targetBlock(800+400*target, g, valid)
}
func (e *Engine) targetBlock(rpm, g float64, valid bool) []byte {
	out := make([]byte, chunk*4)
	if !valid {
		e.amplitude = 0
		e.level = 0
		return out
	}
	target := clamp((rpm-800)/400, 0, 15)
	for i := 0; i < chunk; i++ {
		alpha := 0.00019
		if target < e.level {
			alpha = 0.000085
		}
		e.level += (target - e.level) * alpha
		e.amplitude += (g - e.amplitude) * 0.00045
		lo := int(e.level)
		hi := lo + 1
		if hi > 15 {
			hi = 15
		}
		f := e.level - float64(lo)
		w := e.pos % (rate * 2)
		edge := 441
		for ch := 0; ch < 2; ch++ {
			a := func(k int) float64 {
				x := e.wav[k][w*2+ch]
				if w >= rate*2-edge {
					q := float64(w-(rate*2-edge)) / float64(edge)
					x = x*(1-q) + e.wav[k][(w-(rate*2-edge))*2+ch]*q
				}
				return x
			}
			x := (a(lo)*(1-f) + a(hi)*f) * e.amplitude
			binary.LittleEndian.PutUint16(out[(i*2+ch)*2:], uint16(int16(clamp(x, -.95, .95)*32767)))
		}
		e.pos++
		if e.pos >= rate*2 {
			e.pos = edge
		}
	}
	return out
}
func writeWav(path string, data []byte) error {
	var h bytes.Buffer
	h.WriteString("RIFF")
	binary.Write(&h, binary.LittleEndian, uint32(36+len(data)))
	h.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(2), uint32(rate), uint32(rate * 4), uint16(4), uint16(16)} {
		binary.Write(&h, binary.LittleEndian, v)
	}
	h.WriteString("data")
	binary.Write(&h, binary.LittleEndian, uint32(len(data)))
	h.Write(data)
	return os.WriteFile(path, h.Bytes(), 0644)
}
func engineMain() {
	version := flag.Bool("version", false, "print version")
	mode := flag.String("mode", "speed-monitor", "speed-monitor, speed-play, preview, demo-wav")
	gain := flag.Float64("gain", .05, "gain max .35; verify audio priority parked")
	seconds := flag.Int("seconds", 30, "duration 5..90 seconds")
	logPath := flag.String("log", "speed.jsonl", "new JSONL path")
	parked := flag.Bool("parked", false, "confirm stationary preview")
	confirmed := flag.Bool("audio-route-verified", false, "independent stationary OEM audio-priority validation")
	timbreName := flag.String("timbre", "n-ignition", "character: stock, deep, balanced, crisp or n-ignition")
	seed := flag.Uint("seed", 0, "PRNG seed for reproducible offline renders; 0 = time-based")
	out := flag.String("out", "", "output WAV path (demo-wav); defaults to -log")
	flag.Parse()
	if *version {
		fmt.Println("N-SPORT V6 RACE PRO | default timbre n-ignition | 150ms blocks | timbres: " + strings.Join(timbreNames(), ", "))
		return
	}
	if math.IsNaN(*gain) || math.IsInf(*gain, 0) || *gain < 0 || *gain > dieselMaxGain {
		fmt.Fprintln(os.Stderr, "gain must be 0..0.35")
		os.Exit(2)
	}
	tb, ok := timbreFor(*timbreName)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown timbre %q; choose one of %v\n", *timbreName, timbreNames())
		os.Exit(2)
	}
	var err error
	switch *mode {
	case "speed-monitor", "speed-play":
		err = runSport(tb, *mode, *seconds, *gain, *confirmed, *logPath)
	case "demo-wav":
		dest := *out
		if dest == "" {
			dest = *logPath
		}
		voice := newSportVoiceTuned(tb, uint32(*seed))
		if err = writeWav(dest, proDemoWith(*gain, voice)); err == nil {
			fmt.Fprintf(os.Stderr, "rendered %s: timbre=%s seed=%d gain=%.3f\n", dest, tb.Name, *seed, *gain)
		}
	case "preview":
		err = sportPreview(tb, *gain, uint32(*seed), *parked)
	default:
		err = errors.New("unknown mode")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
