package main

// ZChip Code configuration: a JSON file, every field optional.
//
// Keys are NEVER stored in the config file. Each provider entry
// names an environment variable (api_key_env); the key itself is
// read from the environment at call time. The committed example
// config therefore contains no secrets, and neither does this
// binary.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ProviderConfig is one AI provider plug-in's settings.
type ProviderConfig struct {
	Endpoint  string `json:"endpoint"`
	Model     string `json:"model"`
	APIKeyEnv string `json:"api_key_env"`
}

// Config is the zchip-code configuration file's shape.
type Config struct {
	// ZMathPath is the zmath executable: a name on PATH or a path.
	ZMathPath string `json:"zmath_path"`
	Providers map[string]ProviderConfig `json:"providers"`
}

// DefaultConfig returns the built-in defaults used when no config
// file exists.
func DefaultConfig() Config {
	return Config{
		ZMathPath: "zmath",
		Providers: map[string]ProviderConfig{
			"openai": {
				Endpoint:  "https://api.openai.com/v1/chat/completions",
				Model:     "gpt-4o-mini",
				APIKeyEnv: "OPENAI_API_KEY",
			},
			"meta": {
				Endpoint:  "",
				Model:     "",
				APIKeyEnv: "META_AI_API_KEY",
			},
		},
	}
}

// ConfigPath reports where the config file is looked for, in
// order: $ZCHIP_CODE_CONFIG, ./zchip-code.json, then the per-user
// config directory.
func ConfigPath() string {
	if p := os.Getenv("ZCHIP_CODE_CONFIG"); p != "" {
		return p
	}
	if _, err := os.Stat("zchip-code.json"); err == nil {
		return "zchip-code.json"
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "zchip-code.json"
	}
	return filepath.Join(base, "ZChipCode", "config.json")
}

// LoadConfig reads the config file if present and merges it over
// the defaults. A missing file is not an error.
func LoadConfig() (Config, string, error) {
	cfg := DefaultConfig()
	path := ConfigPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, path, nil
	}
	if err != nil {
		return cfg, path, err
	}
	var fileCfg Config
	if err := json.Unmarshal(data, &fileCfg); err != nil {
		return cfg, path, fmt.Errorf("parsing %s: %w", path, err)
	}
	if fileCfg.ZMathPath != "" {
		cfg.ZMathPath = fileCfg.ZMathPath
	}
	for name, pc := range fileCfg.Providers {
		base := cfg.Providers[name] // zero value for new providers
		if pc.Endpoint != "" {
			base.Endpoint = pc.Endpoint
		}
		if pc.Model != "" {
			base.Model = pc.Model
		}
		if pc.APIKeyEnv != "" {
			base.APIKeyEnv = pc.APIKeyEnv
		}
		cfg.Providers[name] = base
	}
	return cfg, path, nil
}
