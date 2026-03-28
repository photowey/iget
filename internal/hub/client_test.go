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

package hub

import "testing"

func TestParsePlatform(t *testing.T) {
	platform, err := ParsePlatform("linux/amd64")
	if err != nil {
		t.Fatalf("ParsePlatform() error = %v", err)
	}

	if platform.OS != "linux" || platform.Architecture != "amd64" || platform.Variant != "" {
		t.Fatalf("unexpected platform: %#v", platform)
	}
}

func TestSelectManifestDescriptor(t *testing.T) {
	index := ManifestIndex{
		Manifests: []Descriptor{
			{
				Digest: "sha256:first",
				Size:   10,
				Platform: &Platform{
					OS:           "linux",
					Architecture: "arm64",
				},
			},
			{
				Digest: "sha256:second",
				Size:   20,
				Platform: &Platform{
					OS:           "linux",
					Architecture: "amd64",
				},
			},
		},
	}

	descriptor, err := selectManifestDescriptor(index, Platform{OS: "linux", Architecture: "amd64"})
	if err != nil {
		t.Fatalf("selectManifestDescriptor() error = %v", err)
	}

	if descriptor.Digest != "sha256:second" {
		t.Fatalf("unexpected digest: %s", descriptor.Digest)
	}
}

func TestSelectManifestDescriptorVariant(t *testing.T) {
	index := ManifestIndex{
		Manifests: []Descriptor{
			{
				Digest: "sha256:v6",
				Size:   10,
				Platform: &Platform{
					OS:           "linux",
					Architecture: "arm",
					Variant:      "v6",
				},
			},
			{
				Digest: "sha256:v7",
				Size:   10,
				Platform: &Platform{
					OS:           "linux",
					Architecture: "arm",
					Variant:      "v7",
				},
			},
		},
	}

	descriptor, err := selectManifestDescriptor(index, Platform{OS: "linux", Architecture: "arm", Variant: "v7"})
	if err != nil {
		t.Fatalf("selectManifestDescriptor() error = %v", err)
	}

	if descriptor.Digest != "sha256:v7" {
		t.Fatalf("unexpected digest: %s", descriptor.Digest)
	}
}

func TestSelectManifestDescriptorNoMatch(t *testing.T) {
	index := ManifestIndex{
		Manifests: []Descriptor{
			{
				Digest: "sha256:only",
				Size:   10,
				Platform: &Platform{
					OS:           "linux",
					Architecture: "arm64",
				},
			},
		},
	}

	if _, err := selectManifestDescriptor(index, Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("expected selectManifestDescriptor() to fail")
	}
}
