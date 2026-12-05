package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestThemeSettingsDefaultsAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	got, err := readThemeSettings(path)
	if err != nil || got != defaultThemeSettings() {
		t.Fatalf("missing config: %+v %v", got, err)
	}
	for _, tc := range []struct {
		config string
		want   themeSettings
		valid  bool
	}{
		{`{}`, defaultThemeSettings(), true},
		{`{"transition-ms":0,"cooldown-minutes":0}`, themeSettings{0, 0}, true},
		{`{"transition-ms":200,"cooldown-minutes":0.5}`, themeSettings{200, 30000}, true},
		{`{"transition-ms":300,"cooldown-minutes":60}`, themeSettings{300, 3600000}, true},
		{`{"transition-ms":800,"unrelated":true}`, themeSettings{800, 180000}, true},
		{`{"transition-ms":400}`, themeSettings{}, false},
		{`{"transition-ms":"500"}`, themeSettings{}, false},
		{`{"transition-ms":null}`, themeSettings{}, false},
		{`{"cooldown-minutes":0.25}`, themeSettings{}, false},
		{`{"cooldown-minutes":-1}`, themeSettings{}, false},
		{`{"cooldown-minutes":60.5}`, themeSettings{}, false},
		{`{"cooldown-minutes":null}`, themeSettings{}, false},
		{`null`, themeSettings{}, false},
		{`[]`, themeSettings{}, false},
		{`{"cooldown-minutes":`, themeSettings{}, false},
	} {
		t.Run(tc.config, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readThemeSettings(path)
			if (err == nil) != tc.valid || (tc.valid && got != tc.want) {
				t.Fatalf("got %+v, %v; want %+v valid=%v", got, err, tc.want, tc.valid)
			}
		})
	}
}

func TestRunningManagerAppliesSavedSettingsWithoutRestart(t *testing.T) {
	m := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var actions []string
	m.invoke = func(_ session, action string) (result, error) {
		actions = append(actions, action)
		switch action {
		case "install":
			if m.settings != defaultThemeSettings() {
				t.Fatalf("initial settings: %+v", m.settings)
			}
			if err := atomicWrite(filepath.Join(m.root, "config.json"), []byte(`{"transition-ms":800,"cooldown-minutes":0.5}`)); err != nil {
				t.Fatal(err)
			}
		case "configure":
			if m.settings != (themeSettings{800, 30000}) {
				t.Fatalf("live settings: %+v", m.settings)
			}
			cancel()
		}
		return result{Installed: action == "install" || action == "configure"}, nil
	}
	if err := m.serve(ctx); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(actions, ","); got != "status,install,configure,remove" {
		t.Fatal(got)
	}
}

func TestPatchRequiresExplicitSettingsAcknowledgement(t *testing.T) {
	m := fixture(t)
	m.settings = themeSettings{0, 0}
	folder := filepath.Join(m.root, "bin/2995")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		reply string
		valid bool
	}{
		{`{"ok":true,"action":"configure","installed":true,"state":"INSTALLED","runtime":"123@fixture","start_time_ms":1}`, false},
		{`{"ok":true,"action":"configure","installed":true,"state":"INSTALLED","runtime":"123@fixture","start_time_ms":1,"transition_ms":0,"cooldown_ms":0}`, true},
		{`{"ok":true,"action":"configure","installed":true,"state":"INSTALLED","runtime":"123@fixture","start_time_ms":1,"transition_ms":500,"cooldown_ms":0}`, false},
	} {
		script := "#!/bin/sh\n" +
			"test \"$1 $2 $3 $4 $5 $6 $7\" = 'configure --pid 123 --transition-ms 0 --cooldown-ms 0' || exit 9\n" +
			"printf '%s\\n' '" + tc.reply + "'\n"
		if err := os.WriteFile(filepath.Join(folder, "daynight-patch"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := m.patch(session{PID: 123, Start: "99", Firmware: "2995"}, "configure")
		if (err == nil) != tc.valid {
			t.Fatalf("settings acknowledgement valid=%v: %v", tc.valid, err)
		}
	}
}
