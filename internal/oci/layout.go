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
	"fmt"
	"os"
	"path/filepath"

	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/fileutil"
	"github.com/photowey/iget/internal/hub"
)

var marshalIndent = json.MarshalIndent

type layoutFile struct {
	ImageLayoutVersion string `json:"imageLayoutVersion"`
}

type indexFile struct {
	SchemaVersion int              `json:"schemaVersion"`
	MediaType     string           `json:"mediaType,omitempty"`
	Manifests     []hub.Descriptor `json:"manifests"`
}

// BlobPath returns the filesystem path for a blob digest inside an OCI layout.
func BlobPath(root string, digest string) (string, error) {
	algorithm, encoded, err := digestutil.Parse(digest)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "blobs", algorithm, encoded), nil
}

// EnsureBlob validates and writes a blob into an OCI layout when needed.
func EnsureBlob(root string, descriptor hub.Descriptor, payload []byte) (string, error) {
	if descriptor.Digest == "" {
		descriptor.Digest = digestutil.FromBytes(payload)
	}
	if descriptor.Size == 0 {
		descriptor.Size = int64(len(payload))
	}

	if err := digestutil.VerifyBytes(descriptor.Digest, payload); err != nil {
		return "", err
	}
	if descriptor.Size != int64(len(payload)) {
		return "", fmt.Errorf("blob %s size mismatch: expected %d, got %d", descriptor.Digest, descriptor.Size, len(payload))
	}

	path, err := BlobPath(root, descriptor.Digest)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create blob directory: %w", err)
	}

	if current, err := os.ReadFile(path); err == nil {
		if err := digestutil.VerifyBytes(descriptor.Digest, current); err == nil && int64(len(current)) == descriptor.Size {
			return path, nil
		}
	}

	if err := WriteJSON(path, payload); err != nil {
		return "", err
	}

	return path, nil
}

// WriteLayoutFile writes the OCI image layout metadata file.
func WriteLayoutFile(root string) error {
	payload, err := marshalIndent(layoutFile{ImageLayoutVersion: "1.0.0"}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal oci-layout: %w", err)
	}

	return WriteJSON(filepath.Join(root, "oci-layout"), payload)
}

// WriteIndex writes the OCI index.json file for the resolved reference.
func WriteIndex(root string, descriptor hub.Descriptor, refName string) error {
	payload, err := marshalIndent(indexFile{
		SchemaVersion: 2,
		MediaType:     hub.OCIImageIndexMediaType,
		Manifests: []hub.Descriptor{
			{
				MediaType: descriptor.MediaType,
				Digest:    descriptor.Digest,
				Size:      descriptor.Size,
				Annotations: map[string]string{
					"org.opencontainers.image.ref.name": refName,
				},
			},
		},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal index.json: %w", err)
	}

	return WriteJSON(filepath.Join(root, "index.json"), payload)
}

// WriteJSON writes a JSON payload atomically to disk.
func WriteJSON(path string, payload []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}

	tmp := path + ".part"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmp, err)
	}

	if err := fileutil.ReplaceFile(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
