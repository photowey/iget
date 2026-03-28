/*
 * Copyright © 2026-present the iget authors. All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/photowey/iget/internal/defaults"
	"github.com/photowey/iget/internal/fileutil"
	"github.com/photowey/iget/internal/hub"
)

const (
	dirName  = ".iget"
	fileName = "iget.config.json"
)

// Config is the persisted top-level iget configuration document.
type Config struct {
	SchemaVersion int           `json:"schemaVersion"`
	Network       NetworkConfig `json:"network"`
	Pull          PullConfig    `json:"pull"`
}

// NetworkConfig holds proxy configuration for outbound registry traffic.
type NetworkConfig struct {
	Proxy string `json:"proxy"`
}

// PullConfig holds default flags for pull operations.
type PullConfig struct {
	Platform    string `json:"platform"`
	Concurrency int    `json:"concurrency"`
	Timeout     string `json:"timeout"`
	Output      string `json:"output"`
}

// Store reads and writes the persisted iget configuration file.
type Store struct {
	path    string
	homeDir func() (string, error)
}

// Default returns the config used when no user configuration exists.
func Default() Config {
	return Config{
		SchemaVersion: 1,
		Network: NetworkConfig{
			Proxy: "",
		},
		Pull: PullConfig{
			Platform:    "linux/amd64",
			Concurrency: defaults.PullConcurrency(),
			Timeout:     "30m",
			Output:      "",
		},
	}
}

// NewStore creates a store that resolves the default config path from the user home directory.
func NewStore() *Store {
	return &Store{
		homeDir: os.UserHomeDir,
	}
}

// NewStoreWithPath creates a store pinned to a specific config file path.
func NewStoreWithPath(path string) *Store {
	return &Store{
		path:    path,
		homeDir: os.UserHomeDir,
	}
}

// Path resolves the config file path used by the store.
func (s *Store) Path() (string, error) {
	if s.path != "" {
		return s.path, nil
	}

	home, err := s.homeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}

	return filepath.Join(home, dirName, fileName), nil
}

// Load reads the configuration file or returns defaults when it does not exist.
func (s *Store) Load() (Config, error) {
	cfg := Default()

	path, err := s.Path()
	if err != nil {
		return Config{}, err
	}

	payload, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config file %s: %w", path, err)
	}

	if len(strings.TrimSpace(string(payload))) == 0 {
		return cfg, nil
	}

	if err := json.Unmarshal(payload, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config file %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config file %s: %w", path, err)
	}

	return cfg, nil
}

// Save validates and writes the configuration file atomically.
func (s *Store) Save(cfg Config) error {
	path, err := s.Path()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config file %s: %w", path, err)
	}
	payload = append(payload, '\n')

	tmp := path + ".part"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return fmt.Errorf("write temp config file %s: %w", tmp, err)
	}

	if err := fileutil.ReplaceFile(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config file %s: %w", path, err)
	}

	return nil
}

// Validate checks that the configuration contains supported values.
func (c Config) Validate() error {
	if c.SchemaVersion <= 0 {
		return errors.New("schemaVersion must be greater than 0")
	}
	if _, err := hub.ParsePlatform(c.Pull.Platform); err != nil {
		return fmt.Errorf("pull.platform: %w", err)
	}
	if c.Pull.Concurrency <= 0 {
		return errors.New("pull.concurrency must be greater than 0")
	}
	timeout, err := time.ParseDuration(c.Pull.Timeout)
	if err != nil {
		return fmt.Errorf("pull.timeout: %w", err)
	}
	if timeout < 0 {
		return errors.New("pull.timeout must be greater than or equal to 0")
	}
	if c.Network.Proxy != "" {
		proxyURL, err := url.Parse(c.Network.Proxy)
		if err != nil {
			return fmt.Errorf("network.proxy: %w", err)
		}
		if proxyURL.Scheme == "" || proxyURL.Host == "" {
			return errors.New("network.proxy must be a full URL such as http://127.0.0.1:7890")
		}
	}

	return nil
}

// ApplyAssignment updates a config field from a key=value assignment string.
func ApplyAssignment(cfg *Config, assignment string) error {
	key, value, ok := strings.Cut(strings.TrimSpace(assignment), "=")
	if !ok {
		return fmt.Errorf("invalid assignment %q, expected key=value", assignment)
	}

	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)

	switch key {
	case "network.proxy":
		cfg.Network.Proxy = value
	case "pull.platform":
		cfg.Pull.Platform = value
	case "pull.concurrency":
		concurrency, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("parse pull.concurrency: %w", err)
		}
		cfg.Pull.Concurrency = concurrency
	case "pull.timeout":
		cfg.Pull.Timeout = value
	case "pull.output", "pull.outputDir":
		cfg.Pull.Output = value
	default:
		return fmt.Errorf("unsupported config key %q, supported keys: %s", key, strings.Join(SupportedKeys(), ", "))
	}

	return cfg.Validate()
}

// SupportedKeys returns the assignment keys accepted by ApplyAssignment.
func SupportedKeys() []string {
	return []string{
		"network.proxy",
		"pull.platform",
		"pull.concurrency",
		"pull.timeout",
		"pull.output",
	}
}
