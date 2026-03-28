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

import "fmt"

const (
	RegistryURL = "https://registry-1.docker.io"
	AuthURL     = "https://auth.docker.io/token"

	DockerManifestSchema2MediaType = "application/vnd.docker.distribution.manifest.v2+json"
	DockerManifestListMediaType    = "application/vnd.docker.distribution.manifest.list.v2+json"
	OCIImageManifestMediaType      = "application/vnd.oci.image.manifest.v1+json"
	OCIImageIndexMediaType         = "application/vnd.oci.image.index.v1+json"
)

// Descriptor describes a manifest, config, or layer object.
type Descriptor struct {
	MediaType   string            `json:"mediaType,omitempty"`
	Digest      string            `json:"digest"`
	Size        int64             `json:"size"`
	Platform    *Platform         `json:"platform,omitempty"`
	URLs        []string          `json:"urls,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

// Platform identifies an operating system, architecture, and optional variant.
type Platform struct {
	OS           string `json:"os,omitempty"`
	Architecture string `json:"architecture,omitempty"`
	Variant      string `json:"variant,omitempty"`
}

// String returns the normalized os/arch[/variant] form.
func (p Platform) String() string {
	if p.Variant != "" {
		return fmt.Sprintf("%s/%s/%s", p.OS, p.Architecture, p.Variant)
	}
	return fmt.Sprintf("%s/%s", p.OS, p.Architecture)
}

// Manifest represents a single image manifest.
type Manifest struct {
	SchemaVersion int          `json:"schemaVersion"`
	MediaType     string       `json:"mediaType,omitempty"`
	Config        Descriptor   `json:"config"`
	Layers        []Descriptor `json:"layers"`
}

// ManifestIndex represents a manifest list or OCI image index.
type ManifestIndex struct {
	SchemaVersion int          `json:"schemaVersion"`
	MediaType     string       `json:"mediaType,omitempty"`
	Manifests     []Descriptor `json:"manifests"`
}

// ResolvedManifest contains the manifest selected for a concrete platform.
type ResolvedManifest struct {
	Repository string
	Tag        string
	Platform   Platform
	Descriptor Descriptor
	Manifest   Manifest
	Raw        []byte
}
