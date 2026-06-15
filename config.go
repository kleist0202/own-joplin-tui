package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrNoToken signals that no token is configured yet, so the caller can fall
// back to the programmatic authorisation flow.
var ErrNoToken = errors.New("no Joplin token configured")

// Config holds connection settings for the Joplin Data API.
type Config struct {
	// Host is the base URL of the Joplin clipper server, e.g. http://localhost:41184
	Host string `json:"host"`
	// Token is the Web Clipper authorisation token.
	Token string `json:"token"`
}

const defaultHost = "http://localhost:41184"

// configPath returns the path to the config file (~/.config/joplin-tui/config.json).
func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "joplin-tui", "config.json"), nil
}

// LoadConfig resolves configuration from, in order of precedence:
//  1. environment variables (JOPLIN_HOST, JOPLIN_TOKEN)
//  2. the config file (~/.config/joplin-tui/config.json)
func LoadConfig() (Config, error) {
	cfg := Config{Host: defaultHost}

	if p, err := configPath(); err == nil {
		if data, err := os.ReadFile(p); err == nil {
			if err := json.Unmarshal(data, &cfg); err != nil {
				return cfg, fmt.Errorf("parsing %s: %w", p, err)
			}
		}
	}

	if h := os.Getenv("JOPLIN_HOST"); h != "" {
		cfg.Host = h
	}
	if t := os.Getenv("JOPLIN_TOKEN"); t != "" {
		cfg.Token = t
	}
	if cfg.Host == "" {
		cfg.Host = defaultHost
	}

	if cfg.Token == "" {
		return cfg, ErrNoToken
	}
	return cfg, nil
}

// SaveConfig persists the configuration to ~/.config/joplin-tui/config.json,
// creating the directory if needed.
func SaveConfig(cfg Config) error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
