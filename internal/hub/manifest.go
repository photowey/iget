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

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/photowey/iget/internal/digestutil"
)

// ParsePlatform parses an os/arch[/variant] platform string.
func ParsePlatform(raw string) (Platform, error) {
	parts := strings.Split(strings.TrimSpace(raw), "/")
	if len(parts) < 2 || len(parts) > 3 {
		return Platform{}, fmt.Errorf("invalid platform %q, expected os/arch[/variant]", raw)
	}

	platform := Platform{
		OS:           parts[0],
		Architecture: parts[1],
	}
	if platform.OS == "" || platform.Architecture == "" {
		return Platform{}, fmt.Errorf("invalid platform %q, expected os/arch[/variant]", raw)
	}
	if len(parts) == 3 {
		platform.Variant = parts[2]
	}

	return platform, nil
}

// Resolve resolves a tag to a platform-specific manifest.
func (c *Client) Resolve(ctx context.Context, repository string, tag string, platform Platform) (ResolvedManifest, error) {
	raw, descriptor, err := c.fetchManifest(ctx, repository, tag)
	if err != nil {
		return ResolvedManifest{}, err
	}

	if isIndexMediaType(descriptor.MediaType) {
		var index ManifestIndex
		if err := json.Unmarshal(raw, &index); err != nil {
			return ResolvedManifest{}, fmt.Errorf("unmarshal manifest index: %w", err)
		}

		selected, err := selectManifestDescriptor(index, platform)
		if err != nil {
			return ResolvedManifest{}, err
		}

		raw, descriptor, err = c.fetchManifest(ctx, repository, selected.Digest)
		if err != nil {
			return ResolvedManifest{}, err
		}
		if selected.Digest != "" && descriptor.Digest != selected.Digest {
			return ResolvedManifest{}, fmt.Errorf("resolved manifest digest mismatch: expected %s, got %s", selected.Digest, descriptor.Digest)
		}
		if selected.Size > 0 && descriptor.Size != selected.Size {
			return ResolvedManifest{}, fmt.Errorf("resolved manifest size mismatch: expected %d, got %d", selected.Size, descriptor.Size)
		}
		if descriptor.MediaType == "" {
			descriptor.MediaType = selected.MediaType
		}
	}

	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return ResolvedManifest{}, fmt.Errorf("unmarshal manifest: %w", err)
	}

	if descriptor.MediaType == "" {
		descriptor.MediaType = manifest.MediaType
	}
	if descriptor.Digest == "" {
		descriptor.Digest = digestutil.FromBytes(raw)
	}
	if descriptor.Size == 0 {
		descriptor.Size = int64(len(raw))
	}

	return ResolvedManifest{
		Repository: repository,
		Tag:        tag,
		Platform:   platform,
		Descriptor: descriptor,
		Manifest:   manifest,
		Raw:        raw,
	}, nil
}

func (c *Client) fetchManifest(ctx context.Context, repository string, reference string) ([]byte, Descriptor, error) {
	manifestURL := fmt.Sprintf("%s/v2/%s/manifests/%s", RegistryURL, repository, reference)
	resp, err := c.doAuthorized(ctx, repository, "GET", manifestURL, map[string]string{
		"Accept": strings.Join([]string{
			OCIImageIndexMediaType,
			OCIImageManifestMediaType,
			DockerManifestListMediaType,
			DockerManifestSchema2MediaType,
		}, ", "),
	})
	if err != nil {
		return nil, Descriptor{}, fmt.Errorf("fetch manifest %q: %w", reference, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != 200 {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, Descriptor{}, fmt.Errorf("registry returned %s for manifest %q: %s", resp.Status, reference, strings.TrimSpace(string(message)))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, Descriptor{}, fmt.Errorf("read manifest %q: %w", reference, err)
	}

	descriptor := Descriptor{
		MediaType: normalizeMediaType(resp.Header.Get("Content-Type")),
		Digest:    strings.TrimSpace(resp.Header.Get("Docker-Content-Digest")),
		Size:      int64(len(body)),
	}
	if descriptor.Digest == "" {
		descriptor.Digest = digestutil.FromBytes(body)
	}
	if descriptor.MediaType == "" {
		var envelope struct {
			MediaType string `json:"mediaType"`
		}
		if err := json.Unmarshal(body, &envelope); err == nil {
			descriptor.MediaType = envelope.MediaType
		}
	}

	return body, descriptor, nil
}

func selectManifestDescriptor(index ManifestIndex, platform Platform) (Descriptor, error) {
	for _, descriptor := range index.Manifests {
		if descriptor.Platform == nil {
			continue
		}
		if descriptor.Platform.OS != platform.OS {
			continue
		}
		if descriptor.Platform.Architecture != platform.Architecture {
			continue
		}
		if platform.Variant != "" && descriptor.Platform.Variant != platform.Variant {
			continue
		}
		return descriptor, nil
	}

	return Descriptor{}, fmt.Errorf("manifest list does not include platform %s", platform.String())
}

func isIndexMediaType(mediaType string) bool {
	switch normalizeMediaType(mediaType) {
	case DockerManifestListMediaType, OCIImageIndexMediaType:
		return true
	default:
		return false
	}
}

func normalizeMediaType(mediaType string) string {
	if idx := strings.Index(mediaType, ";"); idx >= 0 {
		mediaType = mediaType[:idx]
	}
	return strings.TrimSpace(mediaType)
}
