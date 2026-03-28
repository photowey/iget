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

package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	igetconfig "github.com/photowey/iget/internal/config"
	pullpkg "github.com/photowey/iget/internal/pull"
)

var errTestCmdMarshal = errors.New("marshal failed")

func TestRootCommandImplicitPull(t *testing.T) {
	var (
		out    bytes.Buffer
		stderr bytes.Buffer
		called bool
		source string
	)

	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		called = true
		source = opts.Source
		return pullpkg.Summary{
			OutputDir:        "dist/busybox_1_36_linux_amd64",
			ArchivePath:      "dist/busybox_1_36_linux_amd64-image.tar.gz",
			ArchiveDigest:    "sha256:archive",
			ManifestDigest:   "sha256:manifest",
			ConfigDigest:     "sha256:config",
			LayerCount:       2,
			TotalBlobSize:    42,
			ManifestVerified: true,
			ConfigVerified:   true,
			LayersVerified:   true,
			ArchiveVerified:  true,
			Verification: []string{
				"manifest: resolved manifest descriptor digest == local manifest blob digest == sha256:manifest",
			},
		}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &out,
		Err: &stderr,
	})

	root.SetArgs([]string{"busybox:1.36"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !called {
		t.Fatal("expected pull function to be called")
	}
	if source != "busybox:1.36" {
		t.Fatalf("source = %s, want busybox:1.36", source)
	}
	if !strings.Contains(out.String(), "Saved OCI layout to: dist/busybox_1_36_linux_amd64") {
		t.Fatalf("unexpected stdout: %s", out.String())
	}
	if !strings.Contains(out.String(), "Archive digest:  sha256:archive") {
		t.Fatalf("expected archive digest line, got: %s", out.String())
	}
	if !strings.Contains(out.String(), "Verify:          manifest=[ok]  config=[ok]  layers=[ok | 2/2]  archive=[ok]") {
		t.Fatalf("expected compact verification line, got: %s", out.String())
	}
}

func TestExecutePullReturnsRunError(t *testing.T) {
	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		return pullpkg.Summary{}, context.DeadlineExceeded
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"busybox:1.36"})
	if err := root.Execute(); err == nil {
		t.Fatal("Execute() error = nil, want runPull error")
	}
}

func TestPullSubcommand(t *testing.T) {
	var called bool

	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		called = true
		if opts.Platform != "linux/arm64" {
			t.Fatalf("platform = %s, want linux/arm64", opts.Platform)
		}
		if opts.Concurrency != 8 {
			t.Fatalf("concurrency = %d, want 8", opts.Concurrency)
		}
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"--platform", "linux/arm64", "--concurrency", "8", "pull", "busybox:1.36"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !called {
		t.Fatal("expected pull function to be called")
	}
}

func TestRootCommandHelpWhenNoArgs(t *testing.T) {
	var out bytes.Buffer

	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &out,
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("expected help output, got: %s", out.String())
	}
}

func TestPullUsesConfigDefaults(t *testing.T) {
	var called bool

	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	cfg := igetconfig.Default()
	cfg.Network.Proxy = "http://127.0.0.1:7890"
	cfg.Pull.Platform = "linux/arm64"
	cfg.Pull.Concurrency = 8
	cfg.Pull.Timeout = "30m"
	cfg.Pull.Output = "D:\\images"
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		called = true
		if opts.Platform != "linux/arm64" {
			t.Fatalf("platform = %s, want linux/arm64", opts.Platform)
		}
		if opts.Proxy != "http://127.0.0.1:7890" {
			t.Fatalf("proxy = %s, want http://127.0.0.1:7890", opts.Proxy)
		}
		if opts.Concurrency != 8 {
			t.Fatalf("concurrency = %d, want 8", opts.Concurrency)
		}
		if opts.Timeout != 30*time.Minute {
			t.Fatalf("timeout = %s, want %s", opts.Timeout, 30*time.Minute)
		}
		if opts.OutputDir != "D:\\images" {
			t.Fatalf("output = %s, want D:\\images", opts.OutputDir)
		}
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("ctx.Deadline() ok = false, want timeout deadline")
		}
		remaining := time.Until(deadline)
		if remaining <= 29*time.Minute || remaining > 30*time.Minute {
			t.Fatalf("remaining timeout = %s, want within (29m,30m]", remaining)
		}
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"busybox:1.36"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !called {
		t.Fatal("expected pull function to be called")
	}
}

func TestPullSupportsDisablingTimeoutViaConfig(t *testing.T) {
	var called bool

	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	cfg := igetconfig.Default()
	cfg.Pull.Timeout = "0"
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		called = true
		if opts.Timeout != 0 {
			t.Fatalf("timeout = %s, want 0", opts.Timeout)
		}
		if _, ok := ctx.Deadline(); ok {
			t.Fatal("ctx.Deadline() ok = true, want no deadline")
		}
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"busybox:1.36"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !called {
		t.Fatal("expected pull function to be called")
	}
}

func TestConfigCommandShowsConfig(t *testing.T) {
	var out bytes.Buffer

	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := igetconfig.NewStoreWithPath(path)
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &out,
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"config"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if !strings.Contains(out.String(), "\"platform\": \"linux/amd64\"") {
		t.Fatalf("expected config output, got: %s", out.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected config command not to create %s, got err = %v", path, err)
	}
}

func TestConfigSetCommandUpdatesConfig(t *testing.T) {
	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"config", "set", "pull.concurrency=8"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Pull.Concurrency != 8 {
		t.Fatalf("concurrency = %d, want 8", cfg.Pull.Concurrency)
	}
}

func TestExecuteUsesProcessStreams(t *testing.T) {
	originalArgs := os.Args
	originalStdin := os.Stdin
	originalStdout := os.Stdout
	originalStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = originalArgs
		os.Stdin = originalStdin
		os.Stdout = originalStdout
		os.Stderr = originalStderr
	})

	stdoutFile, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatalf("CreateTemp(stdout) error = %v", err)
	}
	stderrFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("CreateTemp(stderr) error = %v", err)
	}

	os.Args = []string{"iget"}
	os.Stdout = stdoutFile
	os.Stderr = stderrFile

	if err := Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if err := stdoutFile.Close(); err != nil {
		t.Fatalf("Close(stdout) error = %v", err)
	}
	data, err := os.ReadFile(stdoutFile.Name())
	if err != nil {
		t.Fatalf("ReadFile(stdout) error = %v", err)
	}
	if !strings.Contains(string(data), "Usage:") {
		t.Fatalf("expected help output, got: %s", string(data))
	}
}

func TestConfigSetCommandRejectsInvalidAssignment(t *testing.T) {
	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"config", "set", "pull.concurrency=abc"})
	if err := root.Execute(); err == nil {
		t.Fatal("Execute() error = nil, want invalid assignment error")
	}
}

func TestConfigCommandRejectsMarshalErrors(t *testing.T) {
	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	originalMarshal := configMarshalIndent
	originalStat := configStat
	t.Cleanup(func() {
		configMarshalIndent = originalMarshal
		configStat = originalStat
	})

	configMarshalIndent = func(v any, prefix string, indent string) ([]byte, error) {
		return nil, errTestCmdMarshal
	}
	root.SetArgs([]string{"config"})
	if err := root.Execute(); err == nil {
		t.Fatal("Execute(config marshal error) error = nil, want marshal error")
	}
}

func TestConfigSetCommandRejectsMarshalError(t *testing.T) {
	store := igetconfig.NewStoreWithPath(filepath.Join(t.TempDir(), ".iget", "iget.config.json"))
	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	originalMarshal := configMarshalIndent
	t.Cleanup(func() {
		configMarshalIndent = originalMarshal
	})
	configMarshalIndent = func(v any, prefix string, indent string) ([]byte, error) {
		return nil, errTestCmdMarshal
	}

	root.SetArgs([]string{"config", "set", "pull.concurrency=8"})
	if err := root.Execute(); err == nil {
		t.Fatal("Execute(config set marshal error) error = nil, want marshal error")
	}
}

func TestEnsureConfigRejectsStatErrorsDirectly(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := igetconfig.NewStoreWithPath(path)
	if err := store.Save(igetconfig.Default()); err != nil {
		t.Fatalf("Save(default) error = %v", err)
	}

	originalStat := configStat
	t.Cleanup(func() {
		configStat = originalStat
	})
	configStat = func(path string) (os.FileInfo, error) {
		return nil, os.ErrPermission
	}

	if _, _, err := ensureConfig(store); err == nil {
		t.Fatal("ensureConfig() error = nil, want stat error")
	}
}

func TestEnsureConfigCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := igetconfig.NewStoreWithPath(path)

	_, gotPath, err := ensureConfig(store)
	if err != nil {
		t.Fatalf("ensureConfig() error = %v", err)
	}
	if gotPath != path {
		t.Fatalf("path = %q, want %q", gotPath, path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Stat(%s) error = %v", path, err)
	}
}

func TestEnsureConfigRejectsLoadErrors(t *testing.T) {
	store := igetconfig.NewStoreWithPath(t.TempDir())
	if _, _, err := ensureConfig(store); err == nil {
		t.Fatal("ensureConfig() error = nil, want load error")
	}
}

func TestResolvePullFlagsRejectsInvalidTimeoutInConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".iget", "iget.config.json")
	store := igetconfig.NewStoreWithPath(path)
	if err := store.Save(igetconfig.Default()); err != nil {
		t.Fatalf("Save(default) error = %v", err)
	}
	if err := os.WriteFile(path, []byte(`{
  "schemaVersion": 1,
  "network": {"proxy": ""},
  "pull": {"platform": "linux/amd64", "concurrency": 4, "timeout": "bad-timeout", "output": ""}
}`), 0o644); err != nil {
		t.Fatalf("WriteFile(config) error = %v", err)
	}

	root := newRootCommand(func(ctx context.Context, opts pullpkg.Options) (pullpkg.Summary, error) {
		t.Fatal("pull function should not be called")
		return pullpkg.Summary{}, nil
	}, store, ioStreams{
		In:  strings.NewReader(""),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
	})

	root.SetArgs([]string{"busybox:1.36"})
	if err := root.Execute(); err == nil {
		t.Fatal("Execute() error = nil, want invalid timeout error")
	}
}

func TestHumanBytesFormatsSmallAndLargeValues(t *testing.T) {
	if got := humanBytes(42); got != "42 B" {
		t.Fatalf("humanBytes(42) = %q, want 42 B", got)
	}
	if got := humanBytes(1536); got != "1.5 KiB" {
		t.Fatalf("humanBytes(1536) = %q, want 1.5 KiB", got)
	}
}
