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
	"testing"

	"github.com/photowey/iget/internal/hub"
)

func TestBuildDownloadItems(t *testing.T) {
	items := buildDownloadItems(
		hub.Descriptor{Digest: "sha256:config", Size: 10},
		[]hub.Descriptor{
			{Digest: "sha256:layer1", Size: 20},
			{Digest: "sha256:layer2", Size: 30},
		},
	)

	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
	if items[0].Label != "config" || items[0].IsLayer {
		t.Fatalf("unexpected config item: %#v", items[0])
	}
	if items[1].Label != "layer 1/2" || !items[1].IsLayer {
		t.Fatalf("unexpected layer item: %#v", items[1])
	}
	if items[2].Label != "layer 2/2" || !items[2].IsLayer {
		t.Fatalf("unexpected layer item: %#v", items[2])
	}
}

func TestDedupeDownloadItemsKeepsFirstOccurrenceByDigest(t *testing.T) {
	items := []downloadItem{
		{Descriptor: hub.Descriptor{Digest: "sha256:config"}, Label: "config"},
		{Descriptor: hub.Descriptor{Digest: "sha256:layer1"}, Label: "layer 1/3", IsLayer: true},
		{Descriptor: hub.Descriptor{Digest: "sha256:layer1"}, Label: "layer 2/3", IsLayer: true},
		{Descriptor: hub.Descriptor{Digest: "sha256:layer2"}, Label: "layer 3/3", IsLayer: true},
	}

	deduped := dedupeDownloadItems(items)
	if len(deduped) != 3 {
		t.Fatalf("len(deduped) = %d, want 3", len(deduped))
	}
	if deduped[1].Label != "layer 1/2" {
		t.Fatalf("deduped[1].Label = %q, want layer 1/2", deduped[1].Label)
	}
	if deduped[2].Label != "layer 2/2" {
		t.Fatalf("deduped[2].Label = %q, want layer 2/2", deduped[2].Label)
	}
}

func TestTotalDescriptorSizeAndUniqueDescriptors(t *testing.T) {
	items := []downloadItem{
		{Descriptor: hub.Descriptor{Digest: "sha256:config", Size: 10}},
		{Descriptor: hub.Descriptor{Digest: "sha256:layer", Size: 20}, IsLayer: true},
		{Descriptor: hub.Descriptor{Digest: "sha256:layer", Size: 20}, IsLayer: true},
	}

	unique := uniqueDescriptors(descriptorsFromItems(items))
	if len(unique) != 2 {
		t.Fatalf("len(unique) = %d, want 2", len(unique))
	}
	if totalDescriptorSize(unique) != 30 {
		t.Fatalf("totalDescriptorSize(unique) = %d, want 30", totalDescriptorSize(unique))
	}
	if countLayerItems(items) != 2 {
		t.Fatalf("countLayerItems(items) = %d, want 2", countLayerItems(items))
	}
}

func TestBuildVerificationDetails(t *testing.T) {
	resolved := hub.ResolvedManifest{
		Descriptor: hub.Descriptor{Digest: "sha256:manifest"},
		Manifest: hub.Manifest{
			Config: hub.Descriptor{Digest: "sha256:config"},
			Layers: []hub.Descriptor{
				{Digest: "sha256:layer1"},
				{Digest: "sha256:layer2"},
			},
		},
	}

	details := buildVerificationDetails(resolved, "dist/busybox-image.tar.gz", "sha256:archive")
	if len(details) != 5 {
		t.Fatalf("len(details) = %d, want 5", len(details))
	}
	if details[0] != "manifest: resolved manifest descriptor digest == local manifest blob digest == sha256:manifest" {
		t.Fatalf("unexpected manifest detail: %s", details[0])
	}
	if details[1] != "config: manifest config descriptor digest == local config blob digest == sha256:config" {
		t.Fatalf("unexpected config detail: %s", details[1])
	}
	if details[2] != "layers: manifest layer descriptor digests == local layer blob digests (2/2 passed)" {
		t.Fatalf("unexpected layers detail: %s", details[2])
	}
	if details[3] != "archive: docker tar.gz repo/config/layer paths and digests verified == dist/busybox-image.tar.gz" {
		t.Fatalf("unexpected archive detail: %s", details[3])
	}
	if details[4] != "archive-file: docker tar.gz sha256 == sha256:archive" {
		t.Fatalf("unexpected archive digest detail: %s", details[4])
	}
}
