package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
)

type themeSettings struct {
	TransitionMS int
	CooldownMS   int64
}

func defaultThemeSettings() themeSettings {
	return themeSettings{TransitionMS: 500, CooldownMS: 180000}
}

func readThemeSettings(path string) (themeSettings, error) {
	settings := defaultThemeSettings()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	var config map[string]json.RawMessage
	if json.Unmarshal(data, &config) != nil || config == nil {
		return settings, errors.New("日夜模式配置必须是 JSON 对象")
	}
	for _, field := range []struct {
		key   string
		apply func(float64) bool
	}{
		{"transition-ms", func(value float64) bool {
			switch value {
			case 0, 200, 300, 500, 800:
				settings.TransitionMS = int(value)
				return true
			}
			return false
		}},
		{"cooldown-minutes", func(value float64) bool {
			if value < 0 || value > 60 || math.Trunc(value*2) != value*2 {
				return false
			}
			settings.CooldownMS = int64(value * 60000)
			return true
		}},
	} {
		raw, exists := config[field.key]
		if !exists {
			continue
		}
		var value float64
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &value) != nil || !field.apply(value) {
			return defaultThemeSettings(), fmt.Errorf("日夜模式设置 %s 的值无效", field.key)
		}
	}
	return settings, nil
}
