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

package oci

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/hub"
)

var errTestMarshal = errors.New("marshal failed")

func TestBlobPath(t *testing.T) {
	got, err := BlobPath("/tmp/out", "sha256:abc123")
	if err != nil {
		t.Fatalf("BlobPath() error = %v", err)
	}

	want := filepath.Join("/tmp/out", "blobs", "sha256", "abc123")
	if got != want {
		t.Fatalf("BlobPath() = %q, want %q", got, want)
	}
}

func TestBlobPathRejectsInvalidDigest(t *testing.T) {
	if _, err := BlobPath("/tmp/out", "sha256"); err == nil {
		t.Fatal("BlobPath() error = nil, want invalid digest error")
	}
}

func TestEnsureBlobWritesAndReusesExistingBlob(t *testing.T) {
	root := t.TempDir()
	payload := []byte(`{"schemaVersion":2}`)

	path, err := EnsureBlob(root, hub.Descriptor{}, payload)
	if err != nil {
		t.Fatalf("EnsureBlob() error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if string(data) != string(payload) {
		t.Fatalf("blob payload = %q, want %q", string(data), string(payload))
	}

	blobDir := filepath.Dir(path)
	if err := os.Chmod(blobDir, 0o555); err != nil {
		t.Fatalf("Chmod(%s) error = %v", blobDir, err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(blobDir, 0o755)
	})

	descriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}
	reusedPath, err := EnsureBlob(root, descriptor, payload)
	if err != nil {
		t.Fatalf("EnsureBlob(existing) error = %v", err)
	}
	if reusedPath != path {
		t.Fatalf("EnsureBlob(existing) path = %q, want %q", reusedPath, path)
	}
}

func TestEnsureBlobRejectsMismatchedSize(t *testing.T) {
	root := t.TempDir()
	payload := []byte(`{"schemaVersion":2}`)
	descriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload) + 1),
	}

	if _, err := EnsureBlob(root, descriptor, payload); err == nil {
		t.Fatal("EnsureBlob() error = nil, want size mismatch")
	}
}

func TestEnsureBlobRewritesInvalidExistingBlob(t *testing.T) {
	root := t.TempDir()
	payload := []byte(`{"schemaVersion":2}`)
	descriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}

	path, err := BlobPath(root, descriptor.Digest)
	if err != nil {
		t.Fatalf("BlobPath() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	got, err := EnsureBlob(root, descriptor, payload)
	if err != nil {
		t.Fatalf("EnsureBlob() error = %v", err)
	}
	if got != path {
		t.Fatalf("EnsureBlob() path = %q, want %q", got, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if string(data) != string(payload) {
		t.Fatalf("blob payload = %q, want %q", string(data), string(payload))
	}
}

func TestEnsureBlobRejectsCreateDirFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root-file")
	if err := os.WriteFile(root, []byte("file"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", root, err)
	}

	payload := []byte(`{"schemaVersion":2}`)
	if _, err := EnsureBlob(root, hub.Descriptor{}, payload); err == nil {
		t.Fatal("EnsureBlob() error = nil, want create directory error")
	}
}

func TestEnsureBlobRejectsWriteFailureWhenBlobPathIsDirectory(t *testing.T) {
	root := t.TempDir()
	payload := []byte(`{"schemaVersion":2}`)
	descriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}

	path, err := BlobPath(root, descriptor.Digest)
	if err != nil {
		t.Fatalf("BlobPath() error = %v", err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", path, err)
	}
	if err := os.WriteFile(filepath.Join(path, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	if _, err := EnsureBlob(root, descriptor, payload); err == nil {
		t.Fatal("EnsureBlob() error = nil, want write failure for blob directory")
	}
}

func TestWriteLayoutFileAndIndex(t *testing.T) {
	root := t.TempDir()
	descriptor := hub.Descriptor{
		MediaType: hub.OCIImageManifestMediaType,
		Digest:    "sha256:manifest",
		Size:      123,
	}

	if err := WriteLayoutFile(root); err != nil {
		t.Fatalf("WriteLayoutFile() error = %v", err)
	}
	if err := WriteIndex(root, descriptor, "1.36"); err != nil {
		t.Fatalf("WriteIndex() error = %v", err)
	}

	var layout layoutFile
	layoutPayload, err := os.ReadFile(filepath.Join(root, "oci-layout"))
	if err != nil {
		t.Fatalf("ReadFile(oci-layout) error = %v", err)
	}
	if err := json.Unmarshal(layoutPayload, &layout); err != nil {
		t.Fatalf("Unmarshal(layout) error = %v", err)
	}
	if layout.ImageLayoutVersion != "1.0.0" {
		t.Fatalf("ImageLayoutVersion = %q, want 1.0.0", layout.ImageLayoutVersion)
	}

	var index indexFile
	indexPayload, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil {
		t.Fatalf("ReadFile(index.json) error = %v", err)
	}
	if err := json.Unmarshal(indexPayload, &index); err != nil {
		t.Fatalf("Unmarshal(index) error = %v", err)
	}
	if len(index.Manifests) != 1 {
		t.Fatalf("len(index.Manifests) = %d, want 1", len(index.Manifests))
	}
	if got := index.Manifests[0].Annotations["org.opencontainers.image.ref.name"]; got != "1.36" {
		t.Fatalf("ref annotation = %q, want 1.36", got)
	}
}

func TestWriteJSONReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "metadata.json")

	if err := WriteJSON(path, []byte(`{"version":1}`)); err != nil {
		t.Fatalf("WriteJSON(first) error = %v", err)
	}
	if err := WriteJSON(path, []byte(`{"version":2}`)); err != nil {
		t.Fatalf("WriteJSON(second) error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if string(data) != `{"version":2}` {
		t.Fatalf("file payload = %q, want %q", string(data), `{"version":2}`)
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file cleanup, got err = %v", err)
	}
}

func TestWriteLayoutFileRejectsWriteError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root-file")
	if err := os.WriteFile(root, []byte("file"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", root, err)
	}

	if err := WriteLayoutFile(root); err == nil {
		t.Fatal("WriteLayoutFile() error = nil, want write error")
	}
}

func TestWriteLayoutFileRejectsMarshalError(t *testing.T) {
	originalMarshal := marshalIndent
	t.Cleanup(func() {
		marshalIndent = originalMarshal
	})
	marshalIndent = func(v any, prefix string, indent string) ([]byte, error) {
		return nil, errTestMarshal
	}

	if err := WriteLayoutFile(t.TempDir()); err == nil {
		t.Fatal("WriteLayoutFile() error = nil, want marshal error")
	}
}

func TestWriteIndexRejectsWriteError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root-file")
	if err := os.WriteFile(root, []byte("file"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", root, err)
	}

	err := WriteIndex(root, hub.Descriptor{
		MediaType: hub.OCIImageManifestMediaType,
		Digest:    "sha256:manifest",
		Size:      123,
	}, "1.36")
	if err == nil {
		t.Fatal("WriteIndex() error = nil, want write error")
	}
}

func TestWriteIndexRejectsMarshalError(t *testing.T) {
	originalMarshal := marshalIndent
	t.Cleanup(func() {
		marshalIndent = originalMarshal
	})
	marshalIndent = func(v any, prefix string, indent string) ([]byte, error) {
		return nil, errTestMarshal
	}

	err := WriteIndex(t.TempDir(), hub.Descriptor{
		MediaType: hub.OCIImageManifestMediaType,
		Digest:    "sha256:manifest",
		Size:      123,
	}, "1.36")
	if err == nil {
		t.Fatal("WriteIndex() error = nil, want marshal error")
	}
}

func TestWriteJSONRejectsReplaceFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.json")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", path, err)
	}
	if err := os.WriteFile(filepath.Join(path, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	if err := WriteJSON(path, []byte(`{"version":1}`)); err == nil {
		t.Fatal("WriteJSON() error = nil, want replace failure")
	}
}
