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
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/photowey/iget/internal/digestutil"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestNewClientUsesDefaultTimeoutWhenNil(t *testing.T) {
	client := NewClient(nil)
	if client.httpClient == nil {
		t.Fatal("httpClient = nil, want default client")
	}
	if client.httpClient.Timeout != 2*time.Minute {
		t.Fatalf("Timeout = %s, want %s", client.httpClient.Timeout, 2*time.Minute)
	}
}

func TestGetTokenCachesToken(t *testing.T) {
	authRequests := 0
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			authRequests++
			if req.URL.Host != "auth.docker.io" {
				t.Fatalf("unexpected host = %s", req.URL.Host)
			}
			return testResponse(http.StatusOK, `{"token":"first-token"}`, nil), nil
		}),
	})

	token, err := client.getToken(context.Background(), "library/busybox", false)
	if err != nil {
		t.Fatalf("getToken(first) error = %v", err)
	}
	if token != "first-token" {
		t.Fatalf("getToken(first) = %q, want first-token", token)
	}

	token, err = client.getToken(context.Background(), "library/busybox", false)
	if err != nil {
		t.Fatalf("getToken(second) error = %v", err)
	}
	if token != "first-token" {
		t.Fatalf("getToken(second) = %q, want first-token", token)
	}
	if authRequests != 1 {
		t.Fatalf("authRequests = %d, want 1", authRequests)
	}
}

func TestGetTokenUsesAccessTokenAndForceRefresh(t *testing.T) {
	authRequests := 0
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			authRequests++
			if authRequests == 1 {
				return testResponse(http.StatusOK, `{"access_token":"first-token"}`, nil), nil
			}
			return testResponse(http.StatusOK, `{"token":"second-token"}`, nil), nil
		}),
	})

	token, err := client.getToken(context.Background(), "library/busybox", false)
	if err != nil {
		t.Fatalf("getToken(initial) error = %v", err)
	}
	if token != "first-token" {
		t.Fatalf("getToken(initial) = %q, want first-token", token)
	}

	token, err = client.getToken(context.Background(), "library/busybox", true)
	if err != nil {
		t.Fatalf("getToken(refresh) error = %v", err)
	}
	if token != "second-token" {
		t.Fatalf("getToken(refresh) = %q, want second-token", token)
	}
	if authRequests != 2 {
		t.Fatalf("authRequests = %d, want 2", authRequests)
	}
}

func TestGetTokenRejectsNonOKResponse(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return testResponse(http.StatusServiceUnavailable, "unavailable", nil), nil
		}),
	})

	if _, err := client.getToken(context.Background(), "library/busybox", false); err == nil {
		t.Fatal("getToken() error = nil, want non-OK error")
	}
}

func TestDoAuthorizedRetriesAfterUnauthorized(t *testing.T) {
	authRequests := 0
	resourceRequests := 0
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				authRequests++
				if authRequests == 1 {
					return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
				}
				return testResponse(http.StatusOK, `{"token":"token-2"}`, nil), nil
			case "registry-1.docker.io":
				resourceRequests++
				authHeader := req.Header.Get("Authorization")
				if resourceRequests == 1 {
					if authHeader != "Bearer token-1" {
						t.Fatalf("Authorization(first) = %q, want Bearer token-1", authHeader)
					}
					return testResponse(http.StatusUnauthorized, "expired", nil), nil
				}
				if authHeader != "Bearer token-2" {
					t.Fatalf("Authorization(second) = %q, want Bearer token-2", authHeader)
				}
				return testResponse(http.StatusOK, "ok", nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	resp, err := client.doAuthorized(
		context.Background(),
		"library/busybox",
		http.MethodGet,
		RegistryURL+"/v2/library/busybox/manifests/latest",
		map[string]string{"Accept": OCIImageManifestMediaType},
	)
	if err != nil {
		t.Fatalf("doAuthorized() error = %v", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll(response) error = %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("response body = %q, want ok", string(body))
	}
	if authRequests != 2 {
		t.Fatalf("authRequests = %d, want 2", authRequests)
	}
	if resourceRequests != 2 {
		t.Fatalf("resourceRequests = %d, want 2", resourceRequests)
	}
	if got := client.tokens["library/busybox"]; got != "token-2" {
		t.Fatalf("cached token = %q, want token-2", got)
	}
}

func TestFetchManifestNormalizesHeadersAndDigest(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[]}`
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, manifest, map[string]string{
					"Content-Type": OCIImageManifestMediaType + "; charset=utf-8",
				}), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	raw, descriptor, err := client.fetchManifest(context.Background(), "library/busybox", "latest")
	if err != nil {
		t.Fatalf("fetchManifest() error = %v", err)
	}

	if string(raw) != manifest {
		t.Fatalf("raw = %q, want %q", string(raw), manifest)
	}
	if descriptor.MediaType != OCIImageManifestMediaType {
		t.Fatalf("MediaType = %q, want %q", descriptor.MediaType, OCIImageManifestMediaType)
	}
	if descriptor.Digest != digestutil.FromBytes([]byte(manifest)) {
		t.Fatalf("Digest = %q, want derived digest", descriptor.Digest)
	}
	if descriptor.Size != int64(len(manifest)) {
		t.Fatalf("Size = %d, want %d", descriptor.Size, len(manifest))
	}
}

func TestResolveSelectsManifestFromIndex(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[{"digest":"sha256:layer","size":20}]}`
	index := fmt.Sprintf(
		`{"schemaVersion":2,"mediaType":"%s","manifests":[{"mediaType":"%s","digest":"sha256:arm64","size":10,"platform":{"os":"linux","architecture":"arm64"}},{"mediaType":"%s","digest":"sha256:amd64","size":%d,"platform":{"os":"linux","architecture":"amd64"}}]}`,
		OCIImageIndexMediaType,
		OCIImageManifestMediaType,
		OCIImageManifestMediaType,
		len(manifest),
	)
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				switch {
				case strings.HasSuffix(req.URL.Path, "/manifests/latest"):
					return testResponse(http.StatusOK, index, map[string]string{
						"Content-Type": OCIImageIndexMediaType,
					}), nil
				case strings.HasSuffix(req.URL.Path, "/manifests/sha256:amd64"):
					return testResponse(http.StatusOK, manifest, map[string]string{
						"Content-Type":          OCIImageManifestMediaType,
						"Docker-Content-Digest": "sha256:amd64",
					}), nil
				default:
					t.Fatalf("unexpected path = %s", req.URL.Path)
					return nil, nil
				}
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	resolved, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if resolved.Descriptor.Digest != "sha256:amd64" {
		t.Fatalf("resolved digest = %q, want sha256:amd64", resolved.Descriptor.Digest)
	}
	if resolved.Descriptor.Size != int64(len(manifest)) {
		t.Fatalf("resolved size = %d, want %d", resolved.Descriptor.Size, len(manifest))
	}
	if resolved.Manifest.Config.Digest != "sha256:config" {
		t.Fatalf("config digest = %q, want sha256:config", resolved.Manifest.Config.Digest)
	}
	if len(resolved.Manifest.Layers) != 1 {
		t.Fatalf("len(layers) = %d, want 1", len(resolved.Manifest.Layers))
	}
}

func TestFetchBlobDownloadsAndReportsProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("a"), 300*1024)
	descriptor := Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}

	progressReports := make([]int64, 0, 2)
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, string(payload), map[string]string{
					"Content-Type": "application/octet-stream",
				}), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	dest := filepath.Join(t.TempDir(), "blobs", "sha256", "layer")
	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, func(downloaded int64) {
		progressReports = append(progressReports, downloaded)
	}); err != nil {
		t.Fatalf("FetchBlob() error = %v", err)
	}

	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", dest, err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatal("downloaded blob payload does not match")
	}
	if len(progressReports) == 0 {
		t.Fatal("expected progress callback to be invoked")
	}
	if progressReports[len(progressReports)-1] < 256*1024 {
		t.Fatalf("last progress report = %d, want at least 256KiB", progressReports[len(progressReports)-1])
	}
}

func TestFetchBlobUsesExistingVerifiedFile(t *testing.T) {
	payload := []byte("existing-blob")
	descriptor := Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}

	dest := filepath.Join(t.TempDir(), "blob")
	if err := os.WriteFile(dest, payload, 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", dest, err)
	}

	var reported int64
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP request for verified blob")
			return nil, nil
		}),
	})

	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, func(downloaded int64) {
		reported = downloaded
	}); err != nil {
		t.Fatalf("FetchBlob(existing) error = %v", err)
	}
	if reported != descriptor.Size {
		t.Fatalf("reported = %d, want %d", reported, descriptor.Size)
	}
}

func testResponse(status int, body string, headers map[string]string) *http.Response {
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
