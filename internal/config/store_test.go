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
	"os"
	"path/filepath"
	"testing"

	"github.com/photowey/iget/internal/defaults"
)

func TestLoadReturnsDefaultsWhenConfigMissing(t *testing.T) {
	store := NewStoreWithPath(filepath.Join(t.TempDir(), "iget.config.json"))

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Pull.Platform != "linux/amd64" {
		t.Fatalf("platform = %s, want linux/amd64", cfg.Pull.Platform)
	}
	if cfg.Pull.Concurrency != defaults.PullConcurrency() {
		t.Fatalf("concurrency = %d, want %d", cfg.Pull.Concurrency, defaults.PullConcurrency())
	}
	if cfg.Pull.Timeout != "30m" {
		t.Fatalf("timeout = %s, want 30m", cfg.Pull.Timeout)
	}
	if cfg.Network.Proxy != "" {
		t.Fatalf("proxy = %s, want empty", cfg.Network.Proxy)
	}
}

func TestNewStorePathUsesHomeDir(t *testing.T) {
	store := NewStore()
	store.homeDir = func() (string, error) {
		return filepath.Join(t.TempDir(), "home"), nil
	}

	path, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}

	want := filepath.Join(filepath.Dir(filepath.Dir(path)), dirName, fileName)
	if path != want {
		t.Fatalf("Path() = %q, want %q", path, want)
	}
}

func TestPathRejectsHomeResolutionError(t *testing.T) {
	store := NewStore()
	store.homeDir = func() (string, error) {
		return "", os.ErrPermission
	}

	if _, err := store.Path(); err == nil {
		t.Fatal("Path() error = nil, want home resolution error")
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := NewStoreWithPath(path)

	cfg := Default()
	cfg.Network.Proxy = "http://127.0.0.1:7890"
	cfg.Pull.Platform = "linux/arm64"
	cfg.Pull.Concurrency = 8
	cfg.Pull.Timeout = "30m"
	cfg.Pull.Output = "D:\\images"

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if loaded.Pull.Platform != cfg.Pull.Platform {
		t.Fatalf("platform = %s, want %s", loaded.Pull.Platform, cfg.Pull.Platform)
	}
	if loaded.Network.Proxy != cfg.Network.Proxy {
		t.Fatalf("proxy = %s, want %s", loaded.Network.Proxy, cfg.Network.Proxy)
	}
	if loaded.Pull.Concurrency != cfg.Pull.Concurrency {
		t.Fatalf("concurrency = %d, want %d", loaded.Pull.Concurrency, cfg.Pull.Concurrency)
	}
	if loaded.Pull.Timeout != cfg.Pull.Timeout {
		t.Fatalf("timeout = %s, want %s", loaded.Pull.Timeout, cfg.Pull.Timeout)
	}
	if loaded.Pull.Output != cfg.Pull.Output {
		t.Fatalf("output = %s, want %s", loaded.Pull.Output, cfg.Pull.Output)
	}
}

func TestLoadReturnsDefaultsForEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iget.config.json")
	if err := os.WriteFile(path, []byte(" \n\t "), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	cfg, err := NewStoreWithPath(path).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg != Default() {
		t.Fatalf("Load() = %#v, want defaults %#v", cfg, Default())
	}
}

func TestLoadRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iget.config.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	if _, err := NewStoreWithPath(path).Load(); err == nil {
		t.Fatal("Load() error = nil, want decode error")
	}
}

func TestLoadRejectsInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iget.config.json")
	payload := `{"schemaVersion":0,"network":{"proxy":""},"pull":{"platform":"linux/amd64","concurrency":1,"timeout":"15m","output":""}}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	if _, err := NewStoreWithPath(path).Load(); err == nil {
		t.Fatal("Load() error = nil, want validation error")
	}
}

func TestLoadRejectsReadErrors(t *testing.T) {
	if _, err := NewStoreWithPath(t.TempDir()).Load(); err == nil {
		t.Fatal("Load() error = nil, want read error")
	}
}

func TestApplyAssignment(t *testing.T) {
	cfg := Default()

	if err := ApplyAssignment(&cfg, "network.proxy=http://127.0.0.1:7890"); err != nil {
		t.Fatalf("ApplyAssignment(proxy) error = %v", err)
	}
	if err := ApplyAssignment(&cfg, "pull.platform=linux/arm64"); err != nil {
		t.Fatalf("ApplyAssignment(platform) error = %v", err)
	}
	if err := ApplyAssignment(&cfg, "pull.concurrency=8"); err != nil {
		t.Fatalf("ApplyAssignment(concurrency) error = %v", err)
	}
	if err := ApplyAssignment(&cfg, "pull.timeout=30m"); err != nil {
		t.Fatalf("ApplyAssignment(timeout) error = %v", err)
	}
	if err := ApplyAssignment(&cfg, "pull.output=D:\\images"); err != nil {
		t.Fatalf("ApplyAssignment(output) error = %v", err)
	}

	if cfg.Network.Proxy != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %s, want http://127.0.0.1:7890", cfg.Network.Proxy)
	}
	if cfg.Pull.Platform != "linux/arm64" {
		t.Fatalf("platform = %s, want linux/arm64", cfg.Pull.Platform)
	}
	if cfg.Pull.Concurrency != 8 {
		t.Fatalf("concurrency = %d, want 8", cfg.Pull.Concurrency)
	}
	if cfg.Pull.Timeout != "30m" {
		t.Fatalf("timeout = %s, want 30m", cfg.Pull.Timeout)
	}
	if cfg.Pull.Output != "D:\\images" {
		t.Fatalf("output = %s, want D:\\images", cfg.Pull.Output)
	}
}

func TestApplyAssignmentRejectsUnsupportedKey(t *testing.T) {
	cfg := Default()

	if err := ApplyAssignment(&cfg, "registry.host=docker.io"); err == nil {
		t.Fatal("expected ApplyAssignment() to reject unsupported keys")
	}
}

func TestValidateRejectsInvalidProxy(t *testing.T) {
	cfg := Default()
	cfg.Network.Proxy = "127.0.0.1:7890"

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected Validate() to reject invalid proxy")
	}
}

func TestValidateRejectsOtherInvalidFields(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{
			name: "schema version",
			mutate: func(cfg *Config) {
				cfg.SchemaVersion = 0
			},
		},
		{
			name: "platform",
			mutate: func(cfg *Config) {
				cfg.Pull.Platform = "linux"
			},
		},
		{
			name: "concurrency",
			mutate: func(cfg *Config) {
				cfg.Pull.Concurrency = 0
			},
		},
		{
			name: "timeout",
			mutate: func(cfg *Config) {
				cfg.Pull.Timeout = "not-a-duration"
			},
		},
		{
			name: "negative timeout",
			mutate: func(cfg *Config) {
				cfg.Pull.Timeout = "-1s"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			tt.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("Validate() error = nil for %s", tt.name)
			}
		})
	}
}

func TestValidateAllowsZeroTimeout(t *testing.T) {
	cfg := Default()
	cfg.Pull.Timeout = "0"

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestApplyAssignmentRejectsInvalidFormats(t *testing.T) {
	cfg := Default()

	if err := ApplyAssignment(&cfg, "pull.concurrency"); err == nil {
		t.Fatal("ApplyAssignment(missing equals) error = nil, want error")
	}
	if err := ApplyAssignment(&cfg, "pull.concurrency=abc"); err == nil {
		t.Fatal("ApplyAssignment(invalid int) error = nil, want error")
	}
	if err := ApplyAssignment(&cfg, "pull.outputDir=dist/out"); err != nil {
		t.Fatalf("ApplyAssignment(outputDir alias) error = %v", err)
	}
	if cfg.Pull.Output != "dist/out" {
		t.Fatalf("output = %q, want dist/out", cfg.Pull.Output)
	}
}

func TestSaveCreatesConfigDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := NewStoreWithPath(path)

	if err := store.Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Stat(%s) error = %v", path, err)
	}
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	cfg := Default()
	cfg.Pull.Timeout = "invalid"

	if err := NewStoreWithPath(filepath.Join(t.TempDir(), "iget.config.json")).Save(cfg); err == nil {
		t.Fatal("Save() error = nil, want validation error")
	}
}

func TestSaveRejectsReplaceFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iget.config.json")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", path, err)
	}
	if err := os.WriteFile(filepath.Join(path, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	if err := NewStoreWithPath(path).Save(Default()); err == nil {
		t.Fatal("Save() error = nil, want replace failure")
	}
}
