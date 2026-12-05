package smartlight

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestBetterMEBPublicDefaults(t *testing.T) {
	root := filepath.Join("..", "..", "deploy", "plugins", "smartlight-agl")
	raw, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if _, exists := manifest["settings"]; exists {
		t.Fatal("BetterMEB manifest differs from the public release schema")
	}
	args, err := expandConfig([]string{"--config", filepath.Join(root, "config.json"), "carplay", "--state-dir", "data/requests"})
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseOptions(args, io.Discard)
	if err != nil || !options.Apply || !options.AdaptiveFollow || options.FollowMeters != 150 || options.MaxDuration != 15 || options.Interval != 2 || options.Hold != 3 {
		t.Fatalf("packaged defaults did not reach runtime options: %+v, %v", options, err)
	}
}

func TestConfigAppliesExistingSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"schema_version":1,"apply":false,"options":{"base":"http://127.0.0.1:1234/smartlight/","nav-base":"http://127.0.0.1:1234/simplenavigation/","auth-file":"data/light-auth.txt","adaptive-follow":false,"follow-distance":0,"max-duration":22}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := expandConfig([]string{"--config", path, "carplay", "--state-dir", "data/requests"})
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseOptions(args, io.Discard)
	if err != nil || options.Apply || options.AdaptiveFollow || options.FollowMeters != 0 || options.MaxDuration != 22 || options.StateDir != "data/requests" {
		t.Fatalf("monitor settings: %+v, %v", options, err)
	}
	wantAuth := filepath.Join(filepath.Dir(path), "data", "light-auth.txt")
	if options.AuthFile != wantAuth {
		t.Fatalf("auth path = %q, want %q", options.AuthFile, wantAuth)
	}

	args, err = expandConfig([]string{"--config", path, "cleanup", "--state", "data/requests/carplay-example.json"})
	if err != nil {
		t.Fatal(err)
	}
	options, err = parseOptions(args, io.Discard)
	if err != nil || options.AuthFile != wantAuth || options.Base != "" || options.State != "data/requests/carplay-example.json" {
		t.Fatalf("cleanup must use the saved service: %+v, %v", options, err)
	}
}

func TestConfigRejectsRunControlOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, name := range []string{"state-dir", "iterations", "apply", "help"} {
		data := `{"schema_version":1,"apply":false,"options":{"` + name + `":true}}`
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := expandConfig([]string{"--config", path, "carplay"}); err == nil {
			t.Errorf("accepted %q in configuration", name)
		}
	}
}
