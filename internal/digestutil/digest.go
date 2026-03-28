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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// Parse splits a digest string into algorithm and encoded value.
func Parse(digest string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(digest), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid digest %q", digest)
	}
	return parts[0], parts[1], nil
}

// Encoded returns the encoded portion of a digest string.
func Encoded(digest string) (string, error) {
	_, encoded, err := Parse(digest)
	return encoded, err
}

// FromBytes computes a sha256 digest string for a payload.
func FromBytes(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// FromReader computes a sha256 digest string for a stream.
func FromReader(r io.Reader) (string, error) {
	hasher := sha256.New()
	if _, err := io.Copy(hasher, r); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hasher.Sum(nil)), nil
}

// FromFile computes a sha256 digest string for a file.
func FromFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = file.Close()
	}()

	return FromReader(file)
}

// VerifyBytes checks that a payload matches the expected digest.
func VerifyBytes(expected string, payload []byte) error {
	got := FromBytes(payload)
	if got != expected {
		return fmt.Errorf("digest mismatch: expected %s, got %s", expected, got)
	}
	return nil
}
