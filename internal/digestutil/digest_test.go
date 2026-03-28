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

package digestutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAndEncoded(t *testing.T) {
	algorithm, encoded, err := Parse(" sha256:abc123 ")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if algorithm != "sha256" {
		t.Fatalf("algorithm = %q, want sha256", algorithm)
	}
	if encoded != "abc123" {
		t.Fatalf("encoded = %q, want abc123", encoded)
	}

	got, err := Encoded(" sha256:abc123 ")
	if err != nil {
		t.Fatalf("Encoded() error = %v", err)
	}
	if got != "abc123" {
		t.Fatalf("Encoded() = %q, want abc123", got)
	}
}

func TestParseRejectsInvalidDigests(t *testing.T) {
	cases := []string{
		"",
		"sha256",
		":abc123",
		"sha256:",
		"   ",
	}

	for _, input := range cases {
		if _, _, err := Parse(input); err == nil {
			t.Fatalf("Parse(%q) error = nil, want error", input)
		}
	}
}

func TestFromBytesAndVerifyBytes(t *testing.T) {
	payload := []byte("hello")
	const want = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	if got := FromBytes(payload); got != want {
		t.Fatalf("FromBytes() = %q, want %q", got, want)
	}
	if err := VerifyBytes(want, payload); err != nil {
		t.Fatalf("VerifyBytes() error = %v", err)
	}
	if err := VerifyBytes("sha256:deadbeef", payload); err == nil {
		t.Fatal("VerifyBytes() error = nil, want mismatch error")
	}
}

func TestFromReaderAndFromFile(t *testing.T) {
	payload := []byte("hello")
	const want = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	got, err := FromReader(strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("FromReader() error = %v", err)
	}
	if got != want {
		t.Fatalf("FromReader() = %q, want %q", got, want)
	}

	path := filepath.Join(t.TempDir(), "payload.txt")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}

	got, err = FromFile(path)
	if err != nil {
		t.Fatalf("FromFile() error = %v", err)
	}
	if got != want {
		t.Fatalf("FromFile() = %q, want %q", got, want)
	}
}
