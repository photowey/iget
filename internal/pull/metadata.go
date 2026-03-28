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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/photowey/iget/internal/hub"
	"github.com/photowey/iget/internal/oci"
)

var writeMetadataJSON = oci.WriteJSON

func writeMetadata(root string, summary Summary, resolved hub.ResolvedManifest) error {
	blobs := append([]hub.Descriptor{resolved.Manifest.Config}, resolved.Manifest.Layers...)
	payload, err := json.MarshalIndent(metadataFile{
		GeneratedAt:      time.Now().UTC(),
		Source:           summary.Source,
		Reference:        fmt.Sprintf("%s:%s", summary.Repository, summary.Tag),
		Platform:         summary.Platform,
		OutputDir:        summary.OutputDir,
		ArchivePath:      summary.ArchivePath,
		ArchiveDigest:    summary.ArchiveDigest,
		ArchiveVerified:  summary.ArchiveVerified,
		ManifestDigest:   summary.ManifestDigest,
		ManifestMedia:    resolved.Descriptor.MediaType,
		ConfigDigest:     summary.ConfigDigest,
		LayerCount:       summary.LayerCount,
		TotalBlobSize:    summary.TotalBlobSize,
		ManifestVerified: summary.ManifestVerified,
		ConfigVerified:   summary.ConfigVerified,
		LayersVerified:   summary.LayersVerified,
		Verification:     summary.Verification,
		Blobs:            blobs,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal metadata.json: %w", err)
	}

	if err := writeMetadataJSON(filepath.Join(root, "metadata.json"), payload); err != nil {
		return fmt.Errorf("write metadata.json: %w", err)
	}

	return nil
}

func buildVerificationDetails(resolved hub.ResolvedManifest, archivePath string, archiveDigest string) []string {
	return []string{
		fmt.Sprintf("manifest: resolved manifest descriptor digest == local manifest blob digest == %s", resolved.Descriptor.Digest),
		fmt.Sprintf("config: manifest config descriptor digest == local config blob digest == %s", resolved.Manifest.Config.Digest),
		fmt.Sprintf("layers: manifest layer descriptor digests == local layer blob digests (%d/%d passed)", len(resolved.Manifest.Layers), len(resolved.Manifest.Layers)),
		fmt.Sprintf("archive: docker tar.gz repo/config/layer paths and digests verified == %s", archivePath),
		fmt.Sprintf("archive-file: docker tar.gz sha256 == %s", archiveDigest),
	}
}

func descriptorsFromItems(items []downloadItem) []hub.Descriptor {
	descriptors := make([]hub.Descriptor, 0, len(items))
	for _, item := range items {
		descriptors = append(descriptors, item.Descriptor)
	}
	return descriptors
}

func uniqueDescriptors(descriptors []hub.Descriptor) []hub.Descriptor {
	seen := make(map[string]struct{}, len(descriptors))
	out := make([]hub.Descriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if descriptor.Digest == "" {
			continue
		}
		if _, ok := seen[descriptor.Digest]; ok {
			continue
		}
		seen[descriptor.Digest] = struct{}{}
		out = append(out, descriptor)
	}
	return out
}

func totalDescriptorSize(descriptors []hub.Descriptor) int64 {
	total := int64(0)
	for _, descriptor := range descriptors {
		total += descriptor.Size
	}
	return total
}

func safeOutputName(parts ...string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", ".", "_", "@", "_")
	sanitized := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		sanitized = append(sanitized, replacer.Replace(part))
	}
	return strings.Join(sanitized, "_")
}

func defaultOutputName(repository string, tag string, platform string) string {
	return safeOutputName(displayRepositoryName(repository), tag, platform)
}

func displayRepositoryName(repository string) string {
	if strings.HasPrefix(repository, "library/") {
		trimmed := strings.TrimPrefix(repository, "library/")
		if trimmed != "" {
			return trimmed
		}
	}
	return repository
}

func shortDigest(digest string) string {
	if len(digest) <= 19 {
		return digest
	}
	return digest[:19]
}

func formatBytes(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(size)/float64(div), "KMGTPE"[exp])
}

func logf(out io.Writer, format string, args ...any) {
	if out == nil {
		return
	}
	_, _ = fmt.Fprintf(out, format+"\n", args...)
}

func newHTTPClient(proxy string, timeout time.Duration) (*http.Client, error) {
	if strings.TrimSpace(proxy) == "" {
		return &http.Client{Timeout: timeout}, nil
	}

	proxyURL, err := url.Parse(proxy)
	if err != nil {
		return nil, fmt.Errorf("parse proxy URL: %w", err)
	}
	if proxyURL.Scheme == "" || proxyURL.Host == "" {
		return nil, fmt.Errorf("invalid proxy URL %q", proxy)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(proxyURL)

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}, nil
}
