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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/fileutil"
)

var tarballWrite = func(ref name.Reference, img v1.Image, w io.Writer) error {
	return tarball.Write(ref, img, w)
}

// ExportDockerArchive writes a Docker-compatible tar.gz archive from an OCI layout.
func ExportDockerArchive(layoutDir string, archivePath string, repository string, tag string) error {
	lp, err := layout.FromPath(layoutDir)
	if err != nil {
		return fmt.Errorf("open OCI layout %s: %w", layoutDir, err)
	}

	img, err := lp.Image(v1.Hash{})
	if err != nil {
		return fmt.Errorf("read image from OCI layout %s: %w", layoutDir, err)
	}

	ref, err := name.NewTag(fmt.Sprintf("%s:%s", repository, tag), name.WeakValidation)
	if err != nil {
		return fmt.Errorf("build image tag: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return fmt.Errorf("create archive directory: %w", err)
	}

	tmp := archivePath + ".part"
	_ = os.Remove(tmp)

	file, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create archive file %s: %w", tmp, err)
	}

	gzw := gzip.NewWriter(file)
	if err := tarballWrite(ref, img, gzw); err != nil {
		_ = gzw.Close()
		_ = file.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write docker archive: %w", err)
	}
	if err := gzw.Close(); err != nil {
		_ = file.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("close gzip writer: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close archive file: %w", err)
	}

	if err := fileutil.ReplaceFile(tmp, archivePath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("move archive into place: %w", err)
	}

	return nil
}

// DefaultArchivePath returns the archive path used for an exported OCI layout.
func DefaultArchivePath(outputDir string) string {
	return outputDir + "-image.tar.gz"
}

type tarManifestEntry struct {
	Config   string   `json:"Config"`
	RepoTags []string `json:"RepoTags"`
	Layers   []string `json:"Layers"`
}

// VerifyDockerArchive checks that an exported archive contains the expected repo tag and blobs.
func VerifyDockerArchive(archivePath string, repository string, tag string, configDigest string, layerDigests []string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open docker archive %s: %w", archivePath, err)
	}
	defer func() {
		_ = file.Close()
	}()

	gzr, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("open gzip stream for %s: %w", archivePath, err)
	}
	defer func() {
		_ = gzr.Close()
	}()

	tr := tarballReader(gzr)
	targetRef := fmt.Sprintf("%s:%s", repository, tag)

	entries := make(map[string]struct{})
	contentDigests := make(map[string]string)
	var manifestEntries []tarManifestEntry
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry from %s: %w", archivePath, err)
		}

		entries[header.Name] = struct{}{}
		if header.Name != "manifest.json" {
			hasher := sha256.New()
			if _, err := io.Copy(hasher, tr); err != nil {
				return fmt.Errorf("read tar entry from %s: %w", archivePath, err)
			}
			contentDigests[header.Name] = "sha256:" + hex.EncodeToString(hasher.Sum(nil))
			continue
		}

		payload, err := io.ReadAll(tr)
		if err != nil {
			return fmt.Errorf("read manifest.json from %s: %w", archivePath, err)
		}
		if err := json.Unmarshal(payload, &manifestEntries); err != nil {
			return fmt.Errorf("decode manifest.json from %s: %w", archivePath, err)
		}
	}

	if len(manifestEntries) == 0 {
		return fmt.Errorf("archive %s does not contain manifest.json entries", archivePath)
	}

	for _, entry := range manifestEntries {
		if !contains(entry.RepoTags, targetRef) {
			continue
		}
		if entry.Config != configDigest {
			return fmt.Errorf("archive config mismatch: expected %s, got %s", configDigest, entry.Config)
		}
		if len(entry.Layers) != len(layerDigests) {
			return fmt.Errorf("archive layer count mismatch: expected %d, got %d", len(layerDigests), len(entry.Layers))
		}
		if _, ok := entries[entry.Config]; !ok {
			return fmt.Errorf("archive missing config blob %s", entry.Config)
		}
		if contentDigests[entry.Config] != entry.Config {
			return fmt.Errorf("archive config digest mismatch: expected %s, got %s", entry.Config, contentDigests[entry.Config])
		}
		for idx, layerDigest := range layerDigests {
			expectedLayerPath, err := archiveLayerPathFromDigest(layerDigest)
			if err != nil {
				return fmt.Errorf("build archive layer path for %s: %w", layerDigest, err)
			}
			if entry.Layers[idx] != expectedLayerPath {
				return fmt.Errorf("archive layer path mismatch at index %d: expected %s, got %s", idx, expectedLayerPath, entry.Layers[idx])
			}
			if _, ok := entries[expectedLayerPath]; !ok {
				return fmt.Errorf("archive missing layer blob %s", expectedLayerPath)
			}
			if contentDigests[expectedLayerPath] != layerDigest {
				return fmt.Errorf("archive layer digest mismatch: expected %s, got %s", layerDigest, contentDigests[expectedLayerPath])
			}
		}
		return nil
	}

	return fmt.Errorf("archive %s does not contain repo tag %s", archivePath, targetRef)
}

func tarballReader(r io.Reader) *tar.Reader {
	return tar.NewReader(r)
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func archiveLayerPathFromDigest(digest string) (string, error) {
	algorithm, encoded, err := digestutil.Parse(digest)
	if err != nil {
		return "", err
	}
	if algorithm != "sha256" {
		return "", fmt.Errorf("unsupported digest algorithm %q", algorithm)
	}
	return encoded + ".tar.gz", nil
}
