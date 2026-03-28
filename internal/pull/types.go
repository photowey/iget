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
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/photowey/iget/internal/hub"
	"github.com/photowey/iget/internal/progress"
	imageref "github.com/photowey/iget/internal/ref"
)

// Options controls a pull operation.
type Options struct {
	Source      string
	OutputDir   string
	Platform    string
	Proxy       string
	Concurrency int
	Timeout     time.Duration
	Stdout      io.Writer
	Stderr      io.Writer
}

// Summary describes the files and verification results produced by Pull.
type Summary struct {
	Source           string   `json:"source"`
	Repository       string   `json:"repository"`
	Tag              string   `json:"tag"`
	Platform         string   `json:"platform"`
	OutputDir        string   `json:"outputDir"`
	ArchivePath      string   `json:"archivePath"`
	ArchiveDigest    string   `json:"archiveDigest"`
	ArchiveVerified  bool     `json:"archiveVerified"`
	ManifestDigest   string   `json:"manifestDigest"`
	ConfigDigest     string   `json:"configDigest"`
	LayerCount       int      `json:"layerCount"`
	TotalBlobSize    int64    `json:"totalBlobSize"`
	ManifestVerified bool     `json:"manifestVerified"`
	ConfigVerified   bool     `json:"configVerified"`
	LayersVerified   bool     `json:"layersVerified"`
	Verification     []string `json:"verification"`
}

type metadataFile struct {
	GeneratedAt      time.Time        `json:"generatedAt"`
	Source           string           `json:"source"`
	Reference        string           `json:"reference"`
	Platform         string           `json:"platform"`
	OutputDir        string           `json:"outputDir"`
	ArchivePath      string           `json:"archivePath"`
	ArchiveDigest    string           `json:"archiveDigest"`
	ArchiveVerified  bool             `json:"archiveVerified"`
	ManifestDigest   string           `json:"manifestDigest"`
	ManifestMedia    string           `json:"manifestMediaType"`
	ConfigDigest     string           `json:"configDigest"`
	LayerCount       int              `json:"layerCount"`
	TotalBlobSize    int64            `json:"totalBlobSize"`
	ManifestVerified bool             `json:"manifestVerified"`
	ConfigVerified   bool             `json:"configVerified"`
	LayersVerified   bool             `json:"layersVerified"`
	Verification     []string         `json:"verification"`
	Blobs            []hub.Descriptor `json:"blobs"`
}

type downloadItem struct {
	Descriptor hub.Descriptor
	Label      string
	IsLayer    bool
}

type request struct {
	Options   Options
	ImageRef  imageref.Reference
	Platform  hub.Platform
	OutputDir string
}

type execution struct {
	request       request
	client        *hub.Client
	reporter      progress.Reporter
	resolved      hub.ResolvedManifest
	downloadItems []downloadItem
	uniqueBlobs   []hub.Descriptor
	totalBlobSize int64
}

type downloadPlan struct {
	Repository  string
	Root        string
	Items       []downloadItem
	Concurrency int
	Out         io.Writer
	Reporter    progress.Reporter
}

var _ = context.Background
var _ = json.Marshal
