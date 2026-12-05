package smartlight

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type monitorConfig struct {
	SchemaVersion int                        `json:"schema_version"`
	Apply         bool                       `json:"apply"`
	Options       map[string]json.RawMessage `json:"options"`
}

func loadMonitorConfig(path string) (monitorConfig, error) {
	var config monitorConfig
	file, err := os.Open(path)
	if err != nil {
		return config, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 262145))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return config, fmt.Errorf("config must contain one JSON object")
	}
	if config.SchemaVersion != 1 {
		return config, fmt.Errorf("unsupported config schema_version %d", config.SchemaVersion)
	}
	return config, nil
}

// Config paths are relative to the settings file. Explicit CLI flags come last.
func expandConfig(args []string) ([]string, error) {
	if len(args) == 0 || args[0] != "--config" {
		return args, nil
	}
	if len(args) < 3 || (args[2] != "carplay" && args[2] != "cleanup") {
		return nil, fmt.Errorf("--config requires a file followed by carplay or cleanup")
	}
	config, err := loadMonitorConfig(args[1])
	if err != nil {
		return nil, err
	}
	action := args[2]
	expanded := []string{action}
	if action == "carplay" {
		expanded = append(expanded, "--apply="+strconv.FormatBool(config.Apply))
	}
	keys := make([]string, 0, len(config.Options))
	for key := range config.Options {
		if action == "carplay" || key == "auth-file" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" || strings.HasPrefix(key, "-") || strings.ContainsAny(key, "= \t\r\n") {
			return nil, fmt.Errorf("invalid option %q", key)
		}
		switch key {
		case "apply", "state-dir", "recover-state", "iterations", "help", "h":
			return nil, fmt.Errorf("option %q must be set on the command line", key)
		}
		var value any
		if err := json.Unmarshal(config.Options[key], &value); err != nil {
			return nil, err
		}
		var flagValue string
		switch v := value.(type) {
		case string:
			flagValue = v
		case bool:
			flagValue = strconv.FormatBool(v)
		case float64:
			flagValue = strconv.FormatFloat(v, 'g', -1, 64)
		default:
			return nil, fmt.Errorf("option %q must be a string, number or boolean", key)
		}
		if strings.HasSuffix(key, "auth-file") && flagValue != "" && !filepath.IsAbs(flagValue) {
			flagValue = filepath.Join(filepath.Dir(args[1]), flagValue)
		}
		expanded = append(expanded, "--"+key+"="+flagValue)
	}
	return append(expanded, args[3:]...), nil
}
