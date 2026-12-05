package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// From the actual registry dump on this head unit. Read only. No source
// activation, no mixer writes, no OEM priority overrides, no arbitrary URLs.
const audioBase = "http://[::1]:49253/audiomanagement/"

var audioResources = []string{"globals", "volumesettings", "sinks", "connections", "sources"}

type audioResult struct {
	Rows  []map[string]any `json:"rows,omitempty"`
	Error string           `json:"error,omitempty"`
}

func audioRows(v any, kind string) ([]map[string]any, error) {
	root, ok := v.(map[string]any)
	st, _ := root["status"].(string)
	if !ok || st != "ok" {
		return nil, fmt.Errorf("service status not ok")
	}
	data, ok := root["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("expected resource array")
	}
	out := make([]map[string]any, 0, len(data))
	for _, x := range data {
		row, ok := x.(map[string]any)
		if !ok {
			continue
		}
		name, _ := row["name"].(string)
		if kind == "volumesettings" && name != "VolumeEntertainment" {
			continue
		}
		fields := []string{"name", "id", "uri", "audioStatus", "connectStatus", "playStatus", "status", "locked", "value", "valueMin", "valueMax", "entertainmentConnection", "foregroundConnection", "settingFocus", "source", "sink"}
		y := map[string]any{}
		for _, k := range fields {
			if a, ok := row[k]; ok {
				switch b := a.(type) {
				case string, bool, float64:
					y[k] = b
				case map[string]any:
					ref := map[string]any{}
					for _, f := range []string{"id", "uri", "name"} {
						if str, ok := b[f].(string); ok {
							ref[f] = str
						}
					}
					y[k] = ref
				}
			}
		}
		out = append(out, y)
	}
	return out, nil
}
func audioRead(ctx context.Context, h *http.Client, base, kind string) audioResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+kind+"/", nil)
	if err != nil {
		return audioResult{Error: err.Error()}
	}
	r, err := h.Do(req)
	if err != nil {
		return audioResult{Error: err.Error()}
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return audioResult{Error: fmt.Sprintf("HTTP %d", r.StatusCode)}
	}
	var v any
	if err = json.NewDecoder(io.LimitReader(r.Body, 1024*1024)).Decode(&v); err != nil {
		return audioResult{Error: err.Error()}
	}
	rows, err := audioRows(v, kind)
	if err != nil {
		return audioResult{Error: err.Error()}
	}
	return audioResult{Rows: rows}
}
func audioDiagnosisAt(ctx context.Context, h *http.Client, base string) map[string]audioResult {
	out := map[string]audioResult{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, kind := range audioResources {
		wg.Add(1)
		go func(k string) { defer wg.Done(); v := audioRead(ctx, h, base, k); mu.Lock(); out[k] = v; mu.Unlock() }(kind)
	}
	wg.Wait()
	return out
}
func audioDiagnosis(ctx context.Context) map[string]any {
	h := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer h.CloseIdleConnections()
	return map[string]any{"time": time.Now().UTC(), "pcm": pcmStatus(), "service": audioBase, "resources": audioDiagnosisAt(ctx, h, audioBase), "note": "Read-only snapshot; does not establish audio priority or prove audible output. Vehicle PCM evaluation requires explicit parked start; no OEM focus control."}
}
