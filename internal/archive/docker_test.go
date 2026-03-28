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
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
)

func TestDefaultArchivePath(t *testing.T) {
	got := DefaultArchivePath(filepath.Join("dist", "busybox"))
	want := filepath.Join("dist", "busybox") + "-image.tar.gz"
	if got != want {
		t.Fatalf("DefaultArchivePath() = %s, want %s", got, want)
	}
}

func TestExportDockerArchive(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "layout")
	archivePath := filepath.Join(root, "busybox-image.tar.gz")

	idx := mutate.AppendManifests(empty.Index, mutate.IndexAddendum{
		Add: empty.Image,
	})

	if _, err := layout.Write(layoutDir, idx); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}

	if err := ExportDockerArchive(layoutDir, archivePath, "library/busybox", "1.36"); err != nil {
		t.Fatalf("ExportDockerArchive() error = %v", err)
	}

	file, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("Open(%s) error = %v", archivePath, err)
	}
	defer func() {
		_ = file.Close()
	}()

	gzr, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("gzip.NewReader() error = %v", err)
	}
	defer func() {
		_ = gzr.Close()
	}()

	tr := tar.NewReader(gzr)
	foundManifest := false
	for {
		header, err := tr.Next()
		if err != nil {
			break
		}
		if header.Name == "manifest.json" {
			foundManifest = true
			break
		}
	}

	if !foundManifest {
		t.Fatal("expected docker archive to contain manifest.json")
	}

	configName, err := empty.Image.ConfigName()
	if err != nil {
		t.Fatalf("ConfigName() error = %v", err)
	}

	if err := VerifyDockerArchive(archivePath, "library/busybox", "1.36", configName.String(), nil); err != nil {
		t.Fatalf("VerifyDockerArchive() error = %v", err)
	}
}
