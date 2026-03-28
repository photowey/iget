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

package pull

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/photowey/iget/internal/defaults"
	"github.com/photowey/iget/internal/hub"
)

var errTestWriteMetadata = errors.New("write metadata failed")

func TestNormalizeOptionsAppliesDefaults(t *testing.T) {
	options, err := normalizeOptions(Options{Source: "busybox"})
	if err != nil {
		t.Fatalf("normalizeOptions() error = %v", err)
	}

	if options.Stdout == nil {
		t.Fatal("Stdout = nil, want default writer")
	}
	if options.Stderr == nil {
		t.Fatal("Stderr = nil, want default writer")
	}
	if options.Concurrency != defaults.PullConcurrency() {
		t.Fatalf("Concurrency = %d, want %d", options.Concurrency, defaults.PullConcurrency())
	}
}

func TestNormalizeOptionsRejectsMissingSource(t *testing.T) {
	if _, err := normalizeOptions(Options{}); err == nil {
		t.Fatal("normalizeOptions() error = nil, want missing source error")
	}
}

func TestNewRequestBuildsDefaultOutputDir(t *testing.T) {
	req, err := newRequest(Options{
		Source:   "busybox:1.36",
		Platform: "linux/arm64",
	})
	if err != nil {
		t.Fatalf("newRequest() error = %v", err)
	}

	if req.ImageRef.Repository != "library/busybox" {
		t.Fatalf("Repository = %q, want library/busybox", req.ImageRef.Repository)
	}
	if req.ImageRef.Tag != "1.36" {
		t.Fatalf("Tag = %q, want 1.36", req.ImageRef.Tag)
	}
	if req.Platform.String() != "linux/arm64" {
		t.Fatalf("Platform = %q, want linux/arm64", req.Platform.String())
	}

	if req.OutputDir != filepath.Join("dist", "busybox_1_36_linux_arm64") {
		t.Fatalf("OutputDir = %q, want %q", req.OutputDir, filepath.Join("dist", "busybox_1_36_linux_arm64"))
	}
}

func TestNewRequestPreservesExplicitOutputDir(t *testing.T) {
	req, err := newRequest(Options{
		Source:    "busybox:1.36",
		Platform:  "linux/amd64",
		OutputDir: filepath.Join("tmp", "busybox"),
	})
	if err != nil {
		t.Fatalf("newRequest() error = %v", err)
	}

	if req.OutputDir != filepath.Join("tmp", "busybox") {
		t.Fatalf("OutputDir = %q, want %q", req.OutputDir, filepath.Join("tmp", "busybox"))
	}
}

func TestSafeOutputNameShortDigestAndFormatBytes(t *testing.T) {
	if got := defaultOutputName("library/busybox", "1.36", "linux/amd64"); got != "busybox_1_36_linux_amd64" {
		t.Fatalf("defaultOutputName(official) = %q, want busybox_1_36_linux_amd64", got)
	}
	if got := defaultOutputName("bitnami/nginx", "1.36", "linux/amd64"); got != "bitnami_nginx_1_36_linux_amd64" {
		t.Fatalf("defaultOutputName(namespaced) = %q, want bitnami_nginx_1_36_linux_amd64", got)
	}
	if got := safeOutputName("library/busybox", "1.36", "linux/amd64"); got != "library_busybox_1_36_linux_amd64" {
		t.Fatalf("safeOutputName() = %q, want library_busybox_1_36_linux_amd64", got)
	}
	if got := safeOutputName("", "busybox@sha256:abc", ""); got != "busybox_sha256_abc" {
		t.Fatalf("safeOutputName() with empty parts = %q, want busybox_sha256_abc", got)
	}
	if got := shortDigest("sha256:12345678901234567890"); got != "sha256:123456789012" {
		t.Fatalf("shortDigest() = %q, want sha256:123456789012", got)
	}
	if got := shortDigest("sha256:short"); got != "sha256:short" {
		t.Fatalf("shortDigest(short) = %q, want sha256:short", got)
	}
	if got := formatBytes(512); got != "512 B" {
		t.Fatalf("formatBytes(512) = %q, want 512 B", got)
	}
	if got := formatBytes(1536); got != "1.5 KiB" {
		t.Fatalf("formatBytes(1536) = %q, want 1.5 KiB", got)
	}
	if got := formatBytes(1024 * 1024); got != "1.0 MiB" {
		t.Fatalf("formatBytes(1MiB) = %q, want 1.0 MiB", got)
	}
}

func TestNewHTTPClient(t *testing.T) {
	client, err := newHTTPClient("", 30*time.Minute)
	if err != nil {
		t.Fatalf("newHTTPClient(empty) error = %v", err)
	}
	if client.Timeout != 30*time.Minute {
		t.Fatalf("Timeout(empty) = %s, want %s", client.Timeout, 30*time.Minute)
	}

	const proxy = "http://127.0.0.1:7890"
	client, err = newHTTPClient(proxy, 45*time.Minute)
	if err != nil {
		t.Fatalf("newHTTPClient(valid) error = %v", err)
	}
	if client.Timeout != 45*time.Minute {
		t.Fatalf("Timeout(valid) = %s, want %s", client.Timeout, 45*time.Minute)
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport type = %T, want *http.Transport", client.Transport)
	}
	proxyURL, err := transport.Proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: "registry-1.docker.io"}})
	if err != nil {
		t.Fatalf("Proxy() error = %v", err)
	}
	if proxyURL.String() != proxy {
		t.Fatalf("Proxy URL = %q, want %q", proxyURL.String(), proxy)
	}

	if _, err := newHTTPClient("127.0.0.1:7890", 30*time.Minute); err == nil {
		t.Fatal("newHTTPClient(invalid) error = nil, want invalid proxy error")
	}

	client, err = newHTTPClient("", 0)
	if err != nil {
		t.Fatalf("newHTTPClient(no-timeout) error = %v", err)
	}
	if client.Timeout != 0 {
		t.Fatalf("Timeout(no-timeout) = %s, want 0", client.Timeout)
	}
}

func TestWriteMetadataWritesMetadataFile(t *testing.T) {
	root := t.TempDir()
	summary := Summary{
		Source:           "busybox:1.36",
		Repository:       "library/busybox",
		Tag:              "1.36",
		Platform:         "linux/amd64",
		OutputDir:        filepath.Join(root, "dist"),
		ArchivePath:      filepath.Join(root, "dist", "busybox-image.tar.gz"),
		ArchiveDigest:    "sha256:archive",
		ArchiveVerified:  true,
		ManifestDigest:   "sha256:manifest",
		ConfigDigest:     "sha256:config",
		LayerCount:       1,
		TotalBlobSize:    123,
		ManifestVerified: true,
		ConfigVerified:   true,
		LayersVerified:   true,
		Verification:     []string{"manifest: ok"},
	}
	resolved := hub.ResolvedManifest{
		Descriptor: hub.Descriptor{
			MediaType: hub.OCIImageManifestMediaType,
			Digest:    "sha256:manifest",
		},
		Manifest: hub.Manifest{
			Config: hub.Descriptor{Digest: "sha256:config"},
			Layers: []hub.Descriptor{
				{Digest: "sha256:layer"},
			},
		},
	}

	if err := writeMetadata(root, summary, resolved); err != nil {
		t.Fatalf("writeMetadata() error = %v", err)
	}

	payload, err := os.ReadFile(filepath.Join(root, "metadata.json"))
	if err != nil {
		t.Fatalf("ReadFile(metadata.json) error = %v", err)
	}

	var metadata metadataFile
	if err := json.Unmarshal(payload, &metadata); err != nil {
		t.Fatalf("Unmarshal(metadata) error = %v", err)
	}
	if metadata.Reference != "library/busybox:1.36" {
		t.Fatalf("Reference = %q, want library/busybox:1.36", metadata.Reference)
	}
	if metadata.ManifestMedia != hub.OCIImageManifestMediaType {
		t.Fatalf("ManifestMedia = %q, want %q", metadata.ManifestMedia, hub.OCIImageManifestMediaType)
	}
	if metadata.ArchiveDigest != "sha256:archive" {
		t.Fatalf("ArchiveDigest = %q, want sha256:archive", metadata.ArchiveDigest)
	}
	if !metadata.ConfigVerified || !metadata.LayersVerified {
		t.Fatalf("metadata verified flags = %#v, want config/layers verified", metadata)
	}
	if len(metadata.Blobs) != 2 {
		t.Fatalf("len(Blobs) = %d, want 2", len(metadata.Blobs))
	}
}

func TestWriteMetadataRejectsWriteErrors(t *testing.T) {
	originalWriteJSON := writeMetadataJSON
	t.Cleanup(func() {
		writeMetadataJSON = originalWriteJSON
	})
	writeMetadataJSON = func(path string, payload []byte) error {
		return errTestWriteMetadata
	}

	err := writeMetadata(t.TempDir(), Summary{
		Source:           "busybox:1.36",
		Repository:       "library/busybox",
		Tag:              "1.36",
		Platform:         "linux/amd64",
		OutputDir:        "dist/out",
		ArchivePath:      "dist/out-image.tar.gz",
		ArchiveDigest:    "sha256:archive",
		ArchiveVerified:  true,
		ManifestDigest:   "sha256:manifest",
		ConfigDigest:     "sha256:config",
		LayerCount:       0,
		TotalBlobSize:    0,
		ManifestVerified: true,
		ConfigVerified:   true,
		LayersVerified:   true,
	}, hub.ResolvedManifest{
		Descriptor: hub.Descriptor{MediaType: hub.OCIImageManifestMediaType},
		Manifest:   hub.Manifest{Config: hub.Descriptor{Digest: "sha256:config"}},
	})
	if err == nil {
		t.Fatal("writeMetadata() error = nil, want write error")
	}
}

func TestLogfWritesOnlyWhenWriterPresent(t *testing.T) {
	var out strings.Builder
	logf(&out, "hello %s", "world")
	if got := out.String(); got != "hello world\n" {
		t.Fatalf("logf() = %q, want %q", got, "hello world\n")
	}

	logf(nil, "ignored")
}
