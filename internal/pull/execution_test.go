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
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/hub"
	"github.com/photowey/iget/internal/progress"
	imageref "github.com/photowey/iget/internal/ref"
)

type fakeProgressReporter struct {
	resolved   []progress.Summary
	started    []progress.Item
	progressed []struct {
		item       progress.Item
		downloaded int64
	}
	done []struct {
		item           progress.Item
		completedBlobs int64
		totalBlobs     int
		completedLayer int64
		totalLayers    int64
	}
	closed int
}

func (r *fakeProgressReporter) Resolved(summary progress.Summary) {
	r.resolved = append(r.resolved, summary)
}

func (r *fakeProgressReporter) ItemStarted(item progress.Item, _ int64, _ int) {
	r.started = append(r.started, item)
}

func (r *fakeProgressReporter) ItemProgress(item progress.Item, downloaded int64) {
	r.progressed = append(r.progressed, struct {
		item       progress.Item
		downloaded int64
	}{
		item:       item,
		downloaded: downloaded,
	})
}

func (r *fakeProgressReporter) ItemDone(item progress.Item, completedBlobs int64, totalBlobs int, completedLayer int64, totalLayers int64) {
	r.done = append(r.done, struct {
		item           progress.Item
		completedBlobs int64
		totalBlobs     int
		completedLayer int64
		totalLayers    int64
	}{
		item:           item,
		completedBlobs: completedBlobs,
		totalBlobs:     totalBlobs,
		completedLayer: completedLayer,
		totalLayers:    totalLayers,
	})
}

func (r *fakeProgressReporter) Close() {
	r.closed++
}

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestPullEndToEndWithBufferedOutput(t *testing.T) {
	rawManifest, manifestDigest, manifestMediaType, rawConfig, configDigest := emptyImageData(t)

	originalTransport := http.DefaultTransport
	t.Cleanup(func() {
		http.DefaultTransport = originalTransport
	})

	http.DefaultTransport = transportFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "auth.docker.io":
			return pullResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
		case "registry-1.docker.io":
			switch {
			case strings.HasSuffix(req.URL.Path, "/manifests/1.36"):
				return pullResponse(http.StatusOK, string(rawManifest), map[string]string{
					"Content-Type":          manifestMediaType,
					"Docker-Content-Digest": manifestDigest,
				}), nil
			case strings.HasSuffix(req.URL.Path, "/blobs/"+configDigest):
				return pullResponse(http.StatusOK, string(rawConfig), map[string]string{
					"Content-Type": "application/octet-stream",
				}), nil
			default:
				t.Fatalf("unexpected registry path: %s", req.URL.Path)
			}
		default:
			t.Fatalf("unexpected host: %s", req.URL.Host)
		}

		return nil, nil
	})

	outputDir := filepath.Join(t.TempDir(), "busybox")
	var stdout bytes.Buffer

	summary, err := Pull(context.Background(), Options{
		Source:    "busybox:1.36",
		Platform:  "linux/amd64",
		OutputDir: outputDir,
		Stdout:    &stdout,
	})
	if err != nil {
		t.Fatalf("Pull() error = %v", err)
	}

	if summary.Repository != "library/busybox" {
		t.Fatalf("Repository = %q, want library/busybox", summary.Repository)
	}
	if summary.ConfigDigest != configDigest {
		t.Fatalf("ConfigDigest = %q, want %q", summary.ConfigDigest, configDigest)
	}
	if summary.ManifestDigest != manifestDigest {
		t.Fatalf("ManifestDigest = %q, want %q", summary.ManifestDigest, manifestDigest)
	}
	if !summary.ArchiveVerified || !summary.ManifestVerified {
		t.Fatalf("summary verification flags = %#v, want true", summary)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "metadata.json")); err != nil {
		t.Fatalf("metadata.json stat error = %v", err)
	}
	if _, err := os.Stat(summary.ArchivePath); err != nil {
		t.Fatalf("archive stat error = %v", err)
	}

	logOutput := stdout.String()
	if !strings.Contains(logOutput, "Download complete: blobs=1/1, layers=0/0") {
		t.Fatalf("expected download completion log, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "Docker archive ready:") {
		t.Fatalf("expected final archive log, got: %s", logOutput)
	}
}

func TestDownloadBlobsReportsProgressForConfigAndLayer(t *testing.T) {
	configPayload := bytes.Repeat([]byte("c"), 300*1024)
	layerPayload := bytes.Repeat([]byte("l"), 300*1024)

	configDescriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(configPayload),
		Size:   int64(len(configPayload)),
	}
	layerDescriptor := hub.Descriptor{
		Digest: digestutil.FromBytes(layerPayload),
		Size:   int64(len(layerPayload)),
	}

	reporter := &fakeProgressReporter{}
	client := hub.NewClient(&http.Client{
		Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return pullResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				switch {
				case strings.HasSuffix(req.URL.Path, "/blobs/"+configDescriptor.Digest):
					return pullResponse(http.StatusOK, string(configPayload), map[string]string{
						"Content-Type": "application/octet-stream",
					}), nil
				case strings.HasSuffix(req.URL.Path, "/blobs/"+layerDescriptor.Digest):
					return pullResponse(http.StatusOK, string(layerPayload), map[string]string{
						"Content-Type": "application/octet-stream",
					}), nil
				default:
					t.Fatalf("unexpected blob path: %s", req.URL.Path)
				}
			default:
				t.Fatalf("unexpected host: %s", req.URL.Host)
			}

			return nil, nil
		}),
	})

	err := downloadBlobs(context.Background(), client, downloadPlan{
		Repository:  "library/busybox",
		Root:        t.TempDir(),
		Items:       buildDownloadItems(configDescriptor, []hub.Descriptor{layerDescriptor}),
		Concurrency: 1,
		Reporter:    reporter,
	})
	if err != nil {
		t.Fatalf("downloadBlobs() error = %v", err)
	}

	if len(reporter.started) != 2 {
		t.Fatalf("len(started) = %d, want 2", len(reporter.started))
	}
	if len(reporter.progressed) == 0 {
		t.Fatal("expected progress callbacks to be recorded")
	}
	if len(reporter.done) != 2 {
		t.Fatalf("len(done) = %d, want 2", len(reporter.done))
	}
	last := reporter.done[len(reporter.done)-1]
	if !last.item.IsLayer {
		t.Fatalf("last done item = %#v, want layer", last.item)
	}
	if last.completedLayer != 1 || last.totalLayers != 1 {
		t.Fatalf("layer completion = %d/%d, want 1/1", last.completedLayer, last.totalLayers)
	}
}

func TestDownloadBlobsStopsOnInvalidDigest(t *testing.T) {
	reporter := &fakeProgressReporter{}
	client := hub.NewClient(&http.Client{
		Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP request for invalid digest")
			return nil, nil
		}),
	})

	err := downloadBlobs(context.Background(), client, downloadPlan{
		Repository: "library/busybox",
		Root:       t.TempDir(),
		Items: []downloadItem{
			{
				Descriptor: hub.Descriptor{Digest: "sha256", Size: 1},
				Label:      "config",
			},
			{
				Descriptor: hub.Descriptor{Digest: "sha256:next", Size: 1},
				Label:      "layer 1/1",
				IsLayer:    true,
			},
		},
		Concurrency: 1,
		Reporter:    reporter,
	})
	if err == nil {
		t.Fatal("downloadBlobs() error = nil, want invalid digest error")
	}
	if len(reporter.started) != 1 {
		t.Fatalf("len(started) = %d, want 1", len(reporter.started))
	}
}

func TestExecutionReportResolvedAndRenderCompleted(t *testing.T) {
	reporter := &fakeProgressReporter{}
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	var stdout bytes.Buffer
	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   "dist/out",
				Platform:    "linux/amd64",
				Concurrency: 2,
				Stdout:      &stdout,
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: "dist/out",
		},
		reporter: reporter,
		resolved: hub.ResolvedManifest{
			Descriptor: hub.Descriptor{Digest: "sha256:manifest"},
			Manifest: hub.Manifest{
				Config: hub.Descriptor{Digest: "sha256:config", Size: 128},
				Layers: []hub.Descriptor{
					{Digest: "sha256:layer", Size: 896},
				},
			},
		},
		downloadItems: []downloadItem{
			{Descriptor: hub.Descriptor{Digest: "sha256:config", Size: 128}, Label: "config"},
			{Descriptor: hub.Descriptor{Digest: "sha256:layer", Size: 896}, Label: "layer 1/1", IsLayer: true},
		},
		uniqueBlobs: []hub.Descriptor{
			{Digest: "sha256:config", Size: 128},
			{Digest: "sha256:layer", Size: 896},
		},
		totalBlobSize: 1024,
	}

	exec.reportResolved()
	if len(reporter.resolved) != 1 {
		t.Fatalf("len(resolved) = %d, want 1", len(reporter.resolved))
	}
	if reporter.resolved[0].Reference != "library/busybox:1.36" {
		t.Fatalf("resolved reference = %q, want library/busybox:1.36", reporter.resolved[0].Reference)
	}

	summary := exec.newSummary("dist/out-image.tar.gz", "sha256:archive")
	exec.renderCompleted(summary)
	if reporter.closed != 1 {
		t.Fatalf("reporter closed = %d, want 1", reporter.closed)
	}
	if exec.reporter != nil {
		t.Fatal("reporter = non-nil, want nil after renderCompleted")
	}

	view := stdout.String()
	if !strings.Contains(view, "iget pull complete") {
		t.Fatalf("expected completed view, got: %s", view)
	}
	if !strings.Contains(view, "out-image.tar.gz") {
		t.Fatalf("expected archive file name in view, got: %s", view)
	}
}

func TestExecutionCloseClosesReporter(t *testing.T) {
	reporter := &fakeProgressReporter{}
	exec := &execution{reporter: reporter}

	exec.close()
	if reporter.closed != 1 {
		t.Fatalf("reporter closed = %d, want 1", reporter.closed)
	}
	if exec.reporter != nil {
		t.Fatal("reporter = non-nil, want nil after close")
	}
}

func TestExecutionFinalizeWritesMetadataAndArchive(t *testing.T) {
	layoutDir, resolved := writeEmptyLayout(t)
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	var stdout bytes.Buffer
	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   layoutDir,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &stdout,
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: layoutDir,
		},
		resolved:      resolved,
		downloadItems: buildDownloadItems(resolved.Manifest.Config, resolved.Manifest.Layers),
		uniqueBlobs:   []hub.Descriptor{resolved.Manifest.Config},
		totalBlobSize: resolved.Manifest.Config.Size,
	}

	summary, err := exec.finalize()
	if err != nil {
		t.Fatalf("finalize() error = %v", err)
	}

	if summary.ArchivePath == "" {
		t.Fatal("ArchivePath = empty, want generated archive")
	}
	if summary.ArchiveDigest == "" {
		t.Fatal("ArchiveDigest = empty, want generated archive digest")
	}
	if _, err := os.Stat(summary.ArchivePath); err != nil {
		t.Fatalf("archive stat error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(layoutDir, "metadata.json")); err != nil {
		t.Fatalf("metadata.json stat error = %v", err)
	}

	logOutput := stdout.String()
	if !strings.Contains(logOutput, "Digest verification passed:") {
		t.Fatalf("expected digest verification log, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "Docker archive digest:") {
		t.Fatalf("expected archive digest log, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "Docker archive ready:") {
		t.Fatalf("expected archive ready log, got: %s", logOutput)
	}
}

func TestPullRejectsRequestAndExecutionErrors(t *testing.T) {
	if _, err := Pull(context.Background(), Options{}); err == nil {
		t.Fatal("Pull() error = nil, want missing source error")
	}
	if _, err := Pull(context.Background(), Options{
		Source:   "busybox@sha256:abc",
		Platform: "linux/amd64",
	}); err == nil {
		t.Fatal("Pull() error = nil, want invalid image reference error")
	}
	if _, err := Pull(context.Background(), Options{
		Source:   "busybox:1.36",
		Platform: "linux",
	}); err == nil {
		t.Fatal("Pull() error = nil, want invalid platform error")
	}
	if _, err := Pull(context.Background(), Options{
		Source:   "busybox:1.36",
		Platform: "linux/amd64",
		Proxy:    "://bad",
	}); err == nil {
		t.Fatal("Pull() error = nil, want invalid proxy error")
	}
}

func TestExecutionPrepareOutputAndFinalizeFailures(t *testing.T) {
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	fileOutput := filepath.Join(t.TempDir(), "out-file")
	if err := os.WriteFile(fileOutput, []byte("file"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", fileOutput, err)
	}

	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   fileOutput,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &bytes.Buffer{},
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: fileOutput,
		},
		resolved: hub.ResolvedManifest{
			Descriptor: hub.Descriptor{Digest: "sha256:manifest", Size: 10},
			Raw:        []byte("manifest"),
		},
	}

	if err := exec.prepareOutput(); err == nil {
		t.Fatal("prepareOutput() error = nil, want create output directory failure")
	}
	if _, err := exec.finalize(); err == nil {
		t.Fatal("finalize() error = nil, want writeIndex failure")
	}
}

func TestExecutionPrepareOutputVerifyManifestBlobAndExportArchiveFailures(t *testing.T) {
	layoutDir, resolved := writeEmptyLayout(t)
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   layoutDir,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &bytes.Buffer{},
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: layoutDir,
		},
		resolved: resolved,
	}

	exec.resolved.Descriptor.Digest = "sha256:deadbeef"
	if err := exec.prepareOutput(); err == nil {
		t.Fatal("prepareOutput() error = nil, want manifest blob write failure")
	}

	exec.resolved = resolved
	exec.request.OutputDir = t.TempDir()
	if err := exec.verifyManifestBlob(); err == nil {
		t.Fatal("verifyManifestBlob() error = nil, want missing blob error")
	}

	exec.request.OutputDir = t.TempDir()
	if _, _, err := exec.exportArchive(); err == nil {
		t.Fatal("exportArchive() error = nil, want archive export failure without OCI layout files")
	}
}

func TestExecutionFinalizeStopsOnVerifyManifestBlobFailure(t *testing.T) {
	_, resolved := writeEmptyLayout(t)
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	outputDir := t.TempDir()

	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   outputDir,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &bytes.Buffer{},
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: outputDir,
		},
		resolved:      resolved,
		downloadItems: buildDownloadItems(resolved.Manifest.Config, resolved.Manifest.Layers),
		uniqueBlobs:   []hub.Descriptor{resolved.Manifest.Config},
		totalBlobSize: resolved.Manifest.Config.Size,
	}

	if _, err := exec.finalize(); err == nil {
		t.Fatal("finalize() error = nil, want verifyManifestBlob failure")
	}
}

func TestExecutionVerifyManifestBlobSuccessAndLogFinalDetails(t *testing.T) {
	layoutDir, resolved := writeEmptyLayout(t)
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	var stdout bytes.Buffer
	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   layoutDir,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &stdout,
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: layoutDir,
		},
		resolved: resolved,
	}

	if err := exec.verifyManifestBlob(); err != nil {
		t.Fatalf("verifyManifestBlob() error = %v", err)
	}

	exec.logFinalDetails(Summary{ManifestDigest: "sha256:manifest", ArchiveDigest: "sha256:archive", ArchivePath: "dist/archive.tar.gz"})
	if !strings.Contains(stdout.String(), "Digest verification passed: sha256:manifest") {
		t.Fatalf("expected digest verification log, got: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Docker archive digest: sha256:archive") {
		t.Fatalf("expected archive digest log, got: %s", stdout.String())
	}

	stdout.Reset()
	exec.reporter = &fakeProgressReporter{}
	exec.logFinalDetails(Summary{ManifestDigest: "sha256:manifest", ArchiveDigest: "sha256:archive", ArchivePath: "dist/archive.tar.gz"})
	if stdout.Len() != 0 {
		t.Fatalf("expected no output when reporter present, got: %s", stdout.String())
	}
}

func TestExecutionFinalizeStopsOnMetadataWriteError(t *testing.T) {
	layoutDir, resolved := writeEmptyLayout(t)
	imageRef, err := imageref.Parse("busybox:1.36")
	if err != nil {
		t.Fatalf("Parse(image ref) error = %v", err)
	}

	originalWriteJSON := writeMetadataJSON
	t.Cleanup(func() {
		writeMetadataJSON = originalWriteJSON
	})
	writeMetadataJSON = func(path string, payload []byte) error {
		return errTestWriteMetadata
	}

	exec := &execution{
		request: request{
			Options: Options{
				Source:      "busybox:1.36",
				OutputDir:   layoutDir,
				Platform:    "linux/amd64",
				Concurrency: 1,
				Stdout:      &bytes.Buffer{},
			},
			ImageRef:  imageRef,
			Platform:  hub.Platform{OS: "linux", Architecture: "amd64"},
			OutputDir: layoutDir,
		},
		resolved:      resolved,
		downloadItems: buildDownloadItems(resolved.Manifest.Config, resolved.Manifest.Layers),
		uniqueBlobs:   []hub.Descriptor{resolved.Manifest.Config},
		totalBlobSize: resolved.Manifest.Config.Size,
	}

	if _, err := exec.finalize(); err == nil {
		t.Fatal("finalize() error = nil, want metadata write error")
	}
}

func emptyImageData(t *testing.T) ([]byte, string, string, []byte, string) {
	t.Helper()

	rawManifest, err := empty.Image.RawManifest()
	if err != nil {
		t.Fatalf("RawManifest() error = %v", err)
	}
	manifestDigest, err := empty.Image.Digest()
	if err != nil {
		t.Fatalf("Digest() error = %v", err)
	}
	manifest, err := empty.Image.Manifest()
	if err != nil {
		t.Fatalf("Manifest() error = %v", err)
	}
	rawConfig, err := empty.Image.RawConfigFile()
	if err != nil {
		t.Fatalf("RawConfigFile() error = %v", err)
	}
	configDigest, err := empty.Image.ConfigName()
	if err != nil {
		t.Fatalf("ConfigName() error = %v", err)
	}

	return rawManifest, manifestDigest.String(), string(manifest.MediaType), rawConfig, configDigest.String()
}

func writeEmptyLayout(t *testing.T) (string, hub.ResolvedManifest) {
	t.Helper()

	root := t.TempDir()
	idx := mutate.AppendManifests(empty.Index, mutate.IndexAddendum{
		Add: empty.Image,
	})

	if _, err := layout.Write(root, idx); err != nil {
		t.Fatalf("layout.Write() error = %v", err)
	}

	rawManifest, manifestDigest, manifestMediaType, rawConfig, configDigest := emptyImageData(t)
	return root, hub.ResolvedManifest{
		Repository: "library/busybox",
		Tag:        "1.36",
		Platform:   hub.Platform{OS: "linux", Architecture: "amd64"},
		Descriptor: hub.Descriptor{
			MediaType: manifestMediaType,
			Digest:    manifestDigest,
			Size:      int64(len(rawManifest)),
		},
		Manifest: hub.Manifest{
			MediaType: manifestMediaType,
			Config: hub.Descriptor{
				Digest: configDigest,
				Size:   int64(len(rawConfig)),
			},
			Layers: nil,
		},
		Raw: rawManifest,
	}
}

func pullResponse(status int, body string, headers map[string]string) *http.Response {
	header := make(http.Header, len(headers))
	for key, value := range headers {
		header.Set(key, value)
	}

	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
