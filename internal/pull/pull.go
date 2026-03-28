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
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	archiveutil "github.com/photowey/iget/internal/archive"
	"github.com/photowey/iget/internal/defaults"
	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/hub"
	"github.com/photowey/iget/internal/oci"
	"github.com/photowey/iget/internal/progress"
	imageref "github.com/photowey/iget/internal/ref"
)

// Pull downloads an image into an OCI layout, exports a Docker archive, and verifies the result.
func Pull(ctx context.Context, opts Options) (Summary, error) {
	req, err := newRequest(opts)
	if err != nil {
		return Summary{}, err
	}

	exec, err := newExecution(req)
	if err != nil {
		return Summary{}, err
	}
	defer exec.close()

	if err := exec.resolve(ctx); err != nil {
		return Summary{}, err
	}
	if err := exec.prepareOutput(); err != nil {
		return Summary{}, err
	}
	if err := exec.download(ctx); err != nil {
		return Summary{}, err
	}

	return exec.finalize()
}

func newRequest(opts Options) (request, error) {
	options, err := normalizeOptions(opts)
	if err != nil {
		return request{}, err
	}

	imageRef, err := imageref.Parse(options.Source)
	if err != nil {
		return request{}, err
	}

	platform, err := hub.ParsePlatform(options.Platform)
	if err != nil {
		return request{}, err
	}

	outputDir := options.OutputDir
	if outputDir == "" {
		outputDir = filepath.Join("dist", defaultOutputName(imageRef.Repository, imageRef.Tag, platform.String()))
	}

	return request{
		Options:   options,
		ImageRef:  imageRef,
		Platform:  platform,
		OutputDir: outputDir,
	}, nil
}

func normalizeOptions(opts Options) (Options, error) {
	if opts.Source == "" {
		return Options{}, errors.New("image reference is required")
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = defaults.PullConcurrency()
	}
	return opts, nil
}

func newExecution(req request) (*execution, error) {
	httpClient, err := newHTTPClient(req.Options.Proxy, req.Options.Timeout)
	if err != nil {
		return nil, err
	}

	return &execution{
		request:  req,
		client:   hub.NewClient(httpClient),
		reporter: progress.NewTUIReporter(req.Options.Stdout),
	}, nil
}

func (e *execution) close() {
	if e.reporter != nil {
		e.reporter.Close()
		e.reporter = nil
	}
}

func (e *execution) resolve(ctx context.Context) error {
	if e.reporter == nil {
		logf(e.request.Options.Stdout, "Resolving %s for platform %s", e.request.ImageRef.RepositoryTag(), e.request.Platform.String())
	}

	resolved, err := e.client.Resolve(ctx, e.request.ImageRef.Repository, e.request.ImageRef.Tag, e.request.Platform)
	if err != nil {
		return err
	}

	e.resolved = resolved
	e.downloadItems = dedupeDownloadItems(buildDownloadItems(resolved.Manifest.Config, resolved.Manifest.Layers))
	e.uniqueBlobs = uniqueDescriptors(descriptorsFromItems(e.downloadItems))
	e.totalBlobSize = totalDescriptorSize(e.uniqueBlobs)

	return nil
}

func (e *execution) prepareOutput() error {
	if err := os.MkdirAll(e.request.OutputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if _, err := oci.EnsureBlob(e.request.OutputDir, e.resolved.Descriptor, e.resolved.Raw); err != nil {
		return fmt.Errorf("write manifest blob: %w", err)
	}
	if err := oci.WriteLayoutFile(e.request.OutputDir); err != nil {
		return fmt.Errorf("write oci-layout: %w", err)
	}
	return nil
}

func (e *execution) download(ctx context.Context) error {
	e.reportResolved()

	return downloadBlobs(ctx, e.client, downloadPlan{
		Repository:  e.request.ImageRef.Repository,
		Root:        e.request.OutputDir,
		Items:       e.downloadItems,
		Concurrency: e.request.Options.Concurrency,
		Out:         e.request.Options.Stdout,
		Reporter:    e.reporter,
	})
}

func (e *execution) reportResolved() {
	if e.reporter != nil {
		e.reporter.Resolved(e.progressSummary())
		return
	}

	logf(e.request.Options.Stdout, "Resolved manifest: layers=%d, download items=%d, unique blobs=%d, blob bytes=%s",
		len(e.resolved.Manifest.Layers),
		len(e.downloadItems),
		len(e.uniqueBlobs),
		formatBytes(e.totalBlobSize),
	)
	logf(e.request.Options.Stdout, "Output directory: %s", e.request.OutputDir)
	logf(e.request.Options.Stdout, "Starting downloads with concurrency=%d", e.request.Options.Concurrency)
}

func (e *execution) finalize() (Summary, error) {
	if err := e.writeIndex(); err != nil {
		return Summary{}, err
	}
	if err := e.verifyManifestBlob(); err != nil {
		return Summary{}, err
	}

	archivePath, archiveDigest, err := e.exportArchive()
	if err != nil {
		return Summary{}, err
	}

	summary := e.newSummary(archivePath, archiveDigest)
	if err := writeMetadata(e.request.OutputDir, summary, e.resolved); err != nil {
		return Summary{}, err
	}

	e.renderCompleted(summary)
	e.logFinalDetails(summary)

	return summary, nil
}

func (e *execution) writeIndex() error {
	if err := oci.WriteIndex(e.request.OutputDir, e.resolved.Descriptor, e.request.ImageRef.Tag); err != nil {
		return fmt.Errorf("write index.json: %w", err)
	}
	return nil
}

func (e *execution) verifyManifestBlob() error {
	manifestPath, err := oci.BlobPath(e.request.OutputDir, e.resolved.Descriptor.Digest)
	if err != nil {
		return err
	}
	if err := hub.VerifyBlobFile(manifestPath, e.resolved.Descriptor); err != nil {
		return fmt.Errorf("verify local manifest blob: %w", err)
	}
	return nil
}

func (e *execution) exportArchive() (string, string, error) {
	archivePath := archiveutil.DefaultArchivePath(e.request.OutputDir)
	if e.reporter == nil {
		logf(e.request.Options.Stdout, "Exporting docker archive: %s", archivePath)
	}
	if err := archiveutil.ExportDockerArchive(
		e.request.OutputDir,
		archivePath,
		e.request.ImageRef.Repository,
		e.request.ImageRef.Tag); err != nil {
		return "", "", err
	}
	if err := archiveutil.VerifyDockerArchive(
		archivePath,
		e.request.ImageRef.Repository,
		e.request.ImageRef.Tag,
		e.resolved.Manifest.Config.Digest,
		descriptorDigests(e.resolved.Manifest.Layers)); err != nil {
		return "", "", err
	}
	archiveDigest, err := digestutil.FromFile(archivePath)
	if err != nil {
		return "", "", fmt.Errorf("digest docker archive %s: %w", archivePath, err)
	}
	return archivePath, archiveDigest, nil
}

func (e *execution) newSummary(archivePath string, archiveDigest string) Summary {
	return Summary{
		Source:           e.request.Options.Source,
		Repository:       e.request.ImageRef.Repository,
		Tag:              e.request.ImageRef.Tag,
		Platform:         e.request.Platform.String(),
		OutputDir:        e.request.OutputDir,
		ArchivePath:      archivePath,
		ArchiveDigest:    archiveDigest,
		ArchiveVerified:  true,
		ManifestDigest:   e.resolved.Descriptor.Digest,
		ConfigDigest:     e.resolved.Manifest.Config.Digest,
		LayerCount:       len(e.resolved.Manifest.Layers),
		TotalBlobSize:    e.totalBlobSize,
		ManifestVerified: true,
		ConfigVerified:   true,
		LayersVerified:   true,
		Verification:     buildVerificationDetails(e.resolved, archivePath, archiveDigest),
	}
}

func (e *execution) renderCompleted(summary Summary) {
	if e.reporter == nil {
		return
	}

	e.reporter.Close()
	e.reporter = nil
	_, _ = fmt.Fprintln(e.request.Options.Stdout, progress.RenderCompletedView(
		e.request.Options.Stdout,
		e.progressSummary(),
		summary.ArchivePath),
	)
	_, _ = fmt.Fprintln(e.request.Options.Stdout)
}

func descriptorDigests(descriptors []hub.Descriptor) []string {
	digests := make([]string, 0, len(descriptors))
	for _, descriptor := range descriptors {
		digests = append(digests, descriptor.Digest)
	}
	return digests
}

func (e *execution) logFinalDetails(summary Summary) {
	if e.reporter != nil {
		return
	}
	logf(e.request.Options.Stdout, "Digest verification passed: %s", summary.ManifestDigest)
	logf(e.request.Options.Stdout, "Docker archive digest: %s", summary.ArchiveDigest)
	logf(e.request.Options.Stdout, "Docker archive ready: %s", summary.ArchivePath)
}

func (e *execution) progressSummary() progress.Summary {
	return progress.Summary{
		Reference:    e.request.ImageRef.RepositoryTag(),
		Manifest:     e.resolved.Descriptor.Digest,
		Platform:     e.request.Platform.String(),
		OutputDir:    e.request.OutputDir,
		Concurrency:  e.request.Options.Concurrency,
		TotalLayers:  int(countLayerItems(e.downloadItems)),
		TotalItems:   len(e.downloadItems),
		UniqueBlobs:  len(e.uniqueBlobs),
		TotalBlobSum: e.totalBlobSize,
		Items:        toProgressItems(e.downloadItems),
	}
}
