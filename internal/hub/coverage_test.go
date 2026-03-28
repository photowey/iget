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
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photowey/iget/internal/digestutil"
)

type errReadCloser struct {
	data []byte
	err  error
	read bool
}

func (r *errReadCloser) Read(p []byte) (int, error) {
	if !r.read && len(r.data) > 0 {
		r.read = true
		n := copy(p, r.data)
		return n, nil
	}
	return 0, r.err
}

func (r *errReadCloser) Close() error {
	return nil
}

func TestParsePlatformRejectsInvalidValues(t *testing.T) {
	cases := []string{
		"",
		"linux",
		"linux/",
		"/amd64",
		"linux/amd64/v1/extra",
	}

	for _, input := range cases {
		if _, err := ParsePlatform(input); err == nil {
			t.Fatalf("ParsePlatform(%q) error = nil, want error", input)
		}
	}
}

func TestPlatformStringAndIndexMediaTypeHelpers(t *testing.T) {
	if got := (Platform{OS: "linux", Architecture: "arm", Variant: "v7"}).String(); got != "linux/arm/v7" {
		t.Fatalf("Platform.String() = %q, want linux/arm/v7", got)
	}
	if !isIndexMediaType(DockerManifestListMediaType + "; charset=utf-8") {
		t.Fatal("isIndexMediaType(docker list) = false, want true")
	}
	if isIndexMediaType(OCIImageManifestMediaType) {
		t.Fatal("isIndexMediaType(image manifest) = true, want false")
	}
}

func TestFetchManifestRejectsRegistryErrors(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusNotFound, "missing", nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, _, err := client.fetchManifest(context.Background(), "library/busybox", "latest"); err == nil {
		t.Fatal("fetchManifest() error = nil, want registry error")
	}
}

func TestFetchManifestRejectsBodyReadError(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     fmt.Sprintf("%d %s", http.StatusOK, http.StatusText(http.StatusOK)),
					Header:     make(http.Header),
					Body:       &errReadCloser{err: errors.New("read failed")},
				}, nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, _, err := client.fetchManifest(context.Background(), "library/busybox", "latest"); err == nil {
		t.Fatal("fetchManifest() error = nil, want body read error")
	}
}

func TestFetchManifestFallsBackToBodyMediaType(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[]}`
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, manifest, nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	_, descriptor, err := client.fetchManifest(context.Background(), "library/busybox", "latest")
	if err != nil {
		t.Fatalf("fetchManifest() error = %v", err)
	}
	if descriptor.MediaType != OCIImageManifestMediaType {
		t.Fatalf("MediaType = %q, want %q", descriptor.MediaType, OCIImageManifestMediaType)
	}
}

func TestGetTokenRejectsInvalidJSONAndMissingToken(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: "{"},
		{name: "missing token", body: `{"expires_in":300}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewClient(&http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					return testResponse(http.StatusOK, tt.body, nil), nil
				}),
			})

			if _, err := client.getToken(context.Background(), "library/busybox", false); err == nil {
				t.Fatal("getToken() error = nil, want decode/validation error")
			}
		})
	}
}

func TestGetTokenRejectsTransportErrors(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("boom")
		}),
	})

	if _, err := client.getToken(context.Background(), "library/busybox", false); err == nil {
		t.Fatal("getToken() error = nil, want transport error")
	}
}

func TestResolveRejectsInvalidManifestIndexJSON(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, "{", map[string]string{
					"Content-Type": OCIImageIndexMediaType,
				}), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("Resolve() error = nil, want invalid index error")
	}
}

func TestResolveRejectsResolvedDigestMismatch(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[]}`
	index := `{"schemaVersion":2,"mediaType":"` + OCIImageIndexMediaType + `","manifests":[{"mediaType":"` + OCIImageManifestMediaType + `","digest":"sha256:expected","size":` + "118" + `,"platform":{"os":"linux","architecture":"amd64"}}]}`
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
				case strings.HasSuffix(req.URL.Path, "/manifests/sha256:expected"):
					return testResponse(http.StatusOK, manifest, map[string]string{
						"Content-Type":          OCIImageManifestMediaType,
						"Docker-Content-Digest": "sha256:actual",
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

	if _, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("Resolve() error = nil, want digest mismatch")
	}
}

func TestResolveRejectsResolvedSizeMismatch(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[]}`
	index := `{"schemaVersion":2,"mediaType":"` + OCIImageIndexMediaType + `","manifests":[{"mediaType":"` + OCIImageManifestMediaType + `","digest":"sha256:expected","size":1,"platform":{"os":"linux","architecture":"amd64"}}]}`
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
				case strings.HasSuffix(req.URL.Path, "/manifests/sha256:expected"):
					return testResponse(http.StatusOK, manifest, map[string]string{
						"Content-Type":          OCIImageManifestMediaType,
						"Docker-Content-Digest": "sha256:expected",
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

	if _, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("Resolve() error = nil, want size mismatch")
	}
}

func TestResolveRejectsInvalidManifestJSON(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, "{", map[string]string{
					"Content-Type": OCIImageManifestMediaType,
				}), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("Resolve() error = nil, want invalid manifest error")
	}
}

func TestResolveFallsBackToManifestMediaType(t *testing.T) {
	manifest := `{"schemaVersion":2,"mediaType":"` + OCIImageManifestMediaType + `","config":{"digest":"sha256:config","size":10},"layers":[]}`
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, manifest, nil), nil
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
	if resolved.Descriptor.MediaType != OCIImageManifestMediaType {
		t.Fatalf("MediaType = %q, want %q", resolved.Descriptor.MediaType, OCIImageManifestMediaType)
	}
}

func TestResolveRejectsUnmatchedPlatformFromIndex(t *testing.T) {
	index := `{"schemaVersion":2,"mediaType":"` + OCIImageIndexMediaType + `","manifests":[{"mediaType":"` + OCIImageManifestMediaType + `","digest":"sha256:arm64","size":10,"platform":{"os":"linux","architecture":"arm64"}}]}`
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, index, map[string]string{
					"Content-Type": OCIImageIndexMediaType,
				}), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, err := client.Resolve(context.Background(), "library/busybox", "latest", Platform{OS: "linux", Architecture: "amd64"}); err == nil {
		t.Fatal("Resolve() error = nil, want platform mismatch")
	}
}

func TestFetchBlobRejectsRegistryErrors(t *testing.T) {
	descriptor := Descriptor{Digest: "sha256:test", Size: 10}
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusForbidden, "denied", nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, filepath.Join(t.TempDir(), "blob"), nil); err == nil {
		t.Fatal("FetchBlob() error = nil, want registry error")
	}
}

func TestFetchBlobRejectsDigestMismatch(t *testing.T) {
	payload := []byte("payload")
	descriptor := Descriptor{
		Digest: "sha256:deadbeef",
		Size:   int64(len(payload)),
	}
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, string(payload), nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	dest := filepath.Join(t.TempDir(), "blob")
	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, nil); err == nil {
		t.Fatal("FetchBlob() error = nil, want digest mismatch")
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file cleanup, got err = %v", err)
	}
}

func TestFetchBlobRejectsSizeMismatch(t *testing.T) {
	payload := []byte("payload")
	descriptor := Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload) + 1),
	}
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, string(payload), nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, filepath.Join(t.TempDir(), "blob"), nil); err == nil {
		t.Fatal("FetchBlob() error = nil, want size mismatch")
	}
}

func TestFetchBlobReplacesInvalidExistingFile(t *testing.T) {
	validPayload := []byte("valid-payload")
	descriptor := Descriptor{
		Digest: digestutil.FromBytes(validPayload),
		Size:   int64(len(validPayload)),
	}
	dest := filepath.Join(t.TempDir(), "blob")
	if err := os.WriteFile(dest, []byte("stale"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", dest, err)
	}

	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusOK, string(validPayload), nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, nil); err != nil {
		t.Fatalf("FetchBlob() error = %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", dest, err)
	}
	if !bytes.Equal(data, validPayload) {
		t.Fatalf("blob payload = %q, want %q", string(data), string(validPayload))
	}
}

func TestFetchBlobReturnsRemoveInvalidBlobError(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "blob-dir")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", dest, err)
	}
	if err := os.WriteFile(filepath.Join(dest, "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile(keep) error = %v", err)
	}

	descriptor := Descriptor{
		Digest: digestutil.FromBytes([]byte("payload")),
		Size:   int64(len("payload")),
	}
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP request when invalid blob removal fails")
			return nil, nil
		}),
	})

	if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, nil); err == nil {
		t.Fatal("FetchBlob() error = nil, want remove invalid blob error")
	}
}

func TestFetchBlobRejectsTempFileCreateAndReadFailures(t *testing.T) {
	payload := []byte("payload")
	descriptor := Descriptor{
		Digest: digestutil.FromBytes(payload),
		Size:   int64(len(payload)),
	}

	t.Run("temp file create", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "blob")
		if err := os.MkdirAll(dest+".part", 0o755); err != nil {
			t.Fatalf("MkdirAll(tmp dir) error = %v", err)
		}
		if err := os.WriteFile(filepath.Join(dest+".part", "keep"), []byte("keep"), 0o644); err != nil {
			t.Fatalf("WriteFile(keep) error = %v", err)
		}

		client := NewClient(&http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Host {
				case "auth.docker.io":
					return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
				case "registry-1.docker.io":
					return testResponse(http.StatusOK, string(payload), nil), nil
				default:
					t.Fatalf("unexpected host = %s", req.URL.Host)
					return nil, nil
				}
			}),
		})

		if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, nil); err == nil {
			t.Fatal("FetchBlob() error = nil, want temp file create failure")
		}
	})

	t.Run("read error", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "blob")
		client := NewClient(&http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Host {
				case "auth.docker.io":
					return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
				case "registry-1.docker.io":
					return &http.Response{
						StatusCode: http.StatusOK,
						Status:     fmt.Sprintf("%d %s", http.StatusOK, http.StatusText(http.StatusOK)),
						Header:     make(http.Header),
						Body: &errReadCloser{
							data: payload,
							err:  errors.New("read failed"),
						},
					}, nil
				default:
					t.Fatalf("unexpected host = %s", req.URL.Host)
					return nil, nil
				}
			}),
		})

		if err := client.FetchBlob(context.Background(), "library/busybox", descriptor, dest, nil); err == nil {
			t.Fatal("FetchBlob() error = nil, want read failure")
		}
	})
}

func TestVerifyBlobFileRejectsUnsupportedAlgorithmAndMismatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blob")
	if err := os.WriteFile(path, []byte("payload"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	if err := VerifyBlobFile(path, Descriptor{Digest: "sha256"}); err == nil {
		t.Fatal("VerifyBlobFile(parse error) error = nil, want parse error")
	}
	if err := VerifyBlobFile(path, Descriptor{Digest: "md5:abc"}); err == nil {
		t.Fatal("VerifyBlobFile(md5) error = nil, want unsupported algorithm")
	}
	if err := VerifyBlobFile(path, Descriptor{Digest: digestutil.FromBytes([]byte("payload")), Size: 1}); err == nil {
		t.Fatal("VerifyBlobFile(size mismatch) error = nil, want mismatch")
	}
	if err := VerifyBlobFile(path, Descriptor{Digest: "sha256:deadbeef"}); err == nil {
		t.Fatal("VerifyBlobFile(digest mismatch) error = nil, want mismatch")
	}
}

func TestDoAuthorizedFailsAfterRepeatedUnauthorized(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return testResponse(http.StatusUnauthorized, "still denied", nil), nil
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, err := client.doAuthorized(context.Background(), "library/busybox", http.MethodGet, RegistryURL+"/v2/library/busybox/manifests/latest", nil); err == nil {
		t.Fatal("doAuthorized() error = nil, want repeated unauthorized error")
	}
}

func TestDoAuthorizedRejectsBadRequestURLAndTransportError(t *testing.T) {
	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "auth.docker.io":
				return testResponse(http.StatusOK, `{"token":"token-1"}`, nil), nil
			case "registry-1.docker.io":
				return nil, errors.New("transport error")
			default:
				t.Fatalf("unexpected host = %s", req.URL.Host)
				return nil, nil
			}
		}),
	})

	if _, err := client.doAuthorized(context.Background(), "library/busybox", http.MethodGet, "://bad", nil); err == nil {
		t.Fatal("doAuthorized(bad url) error = nil, want request build error")
	}
	if _, err := client.doAuthorized(context.Background(), "library/busybox", http.MethodGet, RegistryURL+"/v2/library/busybox/manifests/latest", nil); err == nil {
		t.Fatal("doAuthorized(transport) error = nil, want transport error")
	}
}
