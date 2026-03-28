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

package archive

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/photowey/iget/internal/digestutil"
)

var errTestTarballWrite = errors.New("tarball write failed")

func TestExportDockerArchiveRejectsMissingLayout(t *testing.T) {
	err := ExportDockerArchive(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "archive.tar.gz"), "library/busybox", "1.36")
	if err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want missing layout error")
	}
}

func TestExportDockerArchiveRejectsLayoutWithoutImage(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	if _, err := layout.Write(layoutDir, empty.Index); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}

	if err := ExportDockerArchive(layoutDir, filepath.Join(root, "archive.tar.gz"), "library/busybox", "1.36"); err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want missing image error")
	}
}

func TestExportDockerArchiveRejectsInvalidTag(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	if _, err := layout.Write(layoutDir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: empty.Image})); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}

	if err := ExportDockerArchive(layoutDir, filepath.Join(root, "archive.tar.gz"), "library/busybox", "bad tag"); err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want invalid tag error")
	}
}

func TestExportDockerArchiveRejectsArchiveDirCreationFailure(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	blocked := filepath.Join(root, "blocked")
	if _, err := layout.Write(layoutDir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: empty.Image})); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}
	if err := os.WriteFile(blocked, []byte("file"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", blocked, err)
	}

	err := ExportDockerArchive(layoutDir, filepath.Join(blocked, "archive.tar.gz"), "library/busybox", "1.36")
	if err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want create directory error")
	}
}

func TestExportDockerArchiveRejectsRenameFailure(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	archivePath := filepath.Join(root, "archive.tar.gz")
	if _, err := layout.Write(layoutDir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: empty.Image})); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}
	if err := os.MkdirAll(archivePath, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", archivePath, err)
	}
	if err := os.WriteFile(filepath.Join(archivePath, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	if err := ExportDockerArchive(layoutDir, archivePath, "library/busybox", "1.36"); err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want rename failure")
	}
}

func TestExportDockerArchiveRejectsTempFileCreateFailure(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	archivePath := filepath.Join(root, "archive.tar.gz")
	if _, err := layout.Write(layoutDir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: empty.Image})); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}
	tmpPath := archivePath + ".part"
	if err := os.MkdirAll(tmpPath, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", tmpPath, err)
	}
	if err := os.WriteFile(filepath.Join(tmpPath, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	if err := ExportDockerArchive(layoutDir, archivePath, "library/busybox", "1.36"); err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want temp file create failure")
	}
}

func TestExportDockerArchivePropagatesTarballWriteFailure(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	archivePath := filepath.Join(root, "archive.tar.gz")
	if _, err := layout.Write(layoutDir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: empty.Image})); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}

	originalWrite := tarballWrite
	t.Cleanup(func() {
		tarballWrite = originalWrite
	})
	tarballWrite = func(ref name.Reference, img v1.Image, w io.Writer) error {
		return errTestTarballWrite
	}

	if err := ExportDockerArchive(layoutDir, archivePath, "library/busybox", "1.36"); err == nil {
		t.Fatal("ExportDockerArchive() error = nil, want tarball write failure")
	}
}

func TestVerifyDockerArchiveRejectsBrokenGzip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.tar.gz")
	if err := os.WriteFile(path, []byte("not-gzip"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", "sha256:config", nil); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want gzip error")
	}
}

func TestVerifyDockerArchiveRejectsMissingManifestEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-manifest.tar.gz")
	writeDockerArchive(t, path, map[string][]byte{
		"config.json": []byte("{}"),
	})

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", "sha256:config", nil); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want missing manifest error")
	}
}

func TestVerifyDockerArchiveRejectsRepoTagMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repo-mismatch.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	writeDockerArchive(t, path, dockerArchiveEntries(configDigest, configPayload, map[string][]byte{
		archiveLayerPath(t, layerDigest): layerPayload,
	}, []string{"library/nginx:1.36"}))

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want repo tag mismatch")
	}
}

func TestVerifyDockerArchiveRejectsConfigMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config-mismatch.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	writeDockerArchive(t, path, dockerArchiveEntries("sha256:other", configPayload, map[string][]byte{
		archiveLayerPath(t, layerDigest): layerPayload,
	}, []string{"library/busybox:1.36"}))

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want config mismatch")
	}
}

func TestVerifyDockerArchiveRejectsLayerCountMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layer-count-mismatch.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerOnePayload := []byte("layer payload one")
	layerOneDigest := digestutil.FromBytes(layerOnePayload)
	layerTwoPayload := []byte("layer payload two")
	layerTwoDigest := digestutil.FromBytes(layerTwoPayload)
	writeDockerArchive(t, path, dockerArchiveEntries(configDigest, configPayload, map[string][]byte{
		archiveLayerPath(t, layerOneDigest): layerOnePayload,
	}, []string{"library/busybox:1.36"}))

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerOneDigest, layerTwoDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want layer count mismatch")
	}
}

func TestVerifyDockerArchiveRejectsMissingConfigBlob(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-config.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	entries := dockerArchiveEntries(configDigest, configPayload, map[string][]byte{
		archiveLayerPath(t, layerDigest): layerPayload,
	}, []string{"library/busybox:1.36"})
	delete(entries, configDigest)
	writeDockerArchive(t, path, entries)

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want missing config blob")
	}
}

func TestVerifyDockerArchiveRejectsMissingLayerBlob(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-layer.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	layerArchivePath := archiveLayerPath(t, layerDigest)
	entries := dockerArchiveEntries(configDigest, configPayload, map[string][]byte{
		layerArchivePath: layerPayload,
	}, []string{"library/busybox:1.36"})
	delete(entries, layerArchivePath)
	writeDockerArchive(t, path, entries)

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want missing layer blob")
	}
}

func TestVerifyDockerArchiveRejectsInvalidManifestJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid-manifest.tar.gz")
	writeDockerArchive(t, path, map[string][]byte{
		"manifest.json": []byte("{"),
	})

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", "sha256:config", []string{"sha256:layer"}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want invalid manifest json error")
	}
}

func TestVerifyDockerArchiveRejectsConfigContentDigestMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config-content-mismatch.tar.gz")
	expectedConfig := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(expectedConfig)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	writeDockerArchive(t, path, map[string][]byte{
		"manifest.json":                  dockerArchiveManifestPayload(configDigest, []string{archiveLayerPath(t, layerDigest)}, []string{"library/busybox:1.36"}),
		configDigest:                     []byte(`{"architecture":"arm64"}`),
		archiveLayerPath(t, layerDigest): layerPayload,
	})

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want config content mismatch")
	}
}

func TestVerifyDockerArchiveRejectsLayerContentDigestMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layer-content-mismatch.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	expectedLayer := []byte("expected layer payload")
	layerDigest := digestutil.FromBytes(expectedLayer)
	writeDockerArchive(t, path, map[string][]byte{
		"manifest.json":                  dockerArchiveManifestPayload(configDigest, []string{archiveLayerPath(t, layerDigest)}, []string{"library/busybox:1.36"}),
		configDigest:                     configPayload,
		archiveLayerPath(t, layerDigest): []byte("tampered layer payload"),
	})

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err == nil {
		t.Fatal("VerifyDockerArchive() error = nil, want layer content mismatch")
	}
}

func TestVerifyDockerArchiveAcceptsDockerLayerArchivePaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "valid-layer-name.tar.gz")
	configPayload := []byte(`{"architecture":"amd64"}`)
	configDigest := digestutil.FromBytes(configPayload)
	layerPayload := []byte("layer payload")
	layerDigest := digestutil.FromBytes(layerPayload)
	writeDockerArchive(t, path, dockerArchiveEntries(configDigest, configPayload, map[string][]byte{
		archiveLayerPath(t, layerDigest): layerPayload,
	}, []string{"library/busybox:1.36"}))

	if err := VerifyDockerArchive(path, "library/busybox", "1.36", configDigest, []string{layerDigest}); err != nil {
		t.Fatalf("VerifyDockerArchive() error = %v", err)
	}
}

func TestContainsReturnsFalseWhenMissing(t *testing.T) {
	if contains([]string{"a", "b"}, "c") {
		t.Fatal("contains() = true, want false")
	}
}

func writeDockerArchive(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create(%s) error = %v", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	gzw := gzip.NewWriter(file)
	defer func() {
		_ = gzw.Close()
	}()

	tw := tar.NewWriter(gzw)
	defer func() {
		_ = tw.Close()
	}()

	for name, payload := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(payload)),
		}); err != nil {
			t.Fatalf("WriteHeader(%s) error = %v", name, err)
		}
		if _, err := tw.Write(payload); err != nil {
			t.Fatalf("Write(%s) error = %v", name, err)
		}
	}
}

func dockerArchiveEntries(config string, configPayload []byte, layers map[string][]byte, repoTags []string) map[string][]byte {
	layerPaths := make([]string, 0, len(layers))
	for layerPath := range layers {
		layerPaths = append(layerPaths, layerPath)
	}
	payload := dockerArchiveManifestPayload(config, layerPaths, repoTags)
	entries := map[string][]byte{
		"manifest.json": payload,
		config:          configPayload,
	}
	for layerPath, layerPayload := range layers {
		entries[layerPath] = layerPayload
	}
	return entries
}

func dockerArchiveManifestPayload(config string, layers []string, repoTags []string) []byte {
	payload, _ := json.Marshal([]tarManifestEntry{{
		Config:   config,
		RepoTags: repoTags,
		Layers:   layers,
	}})
	return payload
}

func archiveLayerPath(t *testing.T, digest string) string {
	t.Helper()

	encoded, err := digestutil.Encoded(digest)
	if err != nil {
		t.Fatalf("Encoded(%q) error = %v", digest, err)
	}
	return encoded + ".tar.gz"
}
