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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/photowey/iget/internal/digestutil"
	"github.com/photowey/iget/internal/fileutil"
)

// FetchBlob downloads a blob unless a verified local copy already exists.
func (c *Client) FetchBlob(ctx context.Context, repository string, descriptor Descriptor, dest string, onProgress func(int64)) error {
	if err := VerifyBlobFile(dest, descriptor); err == nil {
		if onProgress != nil {
			onProgress(descriptor.Size)
		}
		return nil
	} else if !os.IsNotExist(err) {
		if removeErr := os.Remove(dest); removeErr != nil && !os.IsNotExist(removeErr) {
			return fmt.Errorf("remove invalid blob %s: %w", dest, removeErr)
		}
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create blob directory: %w", err)
	}

	blobURL := fmt.Sprintf("%s/v2/%s/blobs/%s", RegistryURL, repository, descriptor.Digest)
	resp, err := c.doAuthorized(ctx, repository, "GET", blobURL, map[string]string{
		"Accept": "application/octet-stream",
	})
	if err != nil {
		return fmt.Errorf("download blob %s: %w", descriptor.Digest, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != 200 {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("registry returned %s for blob %s: %s", resp.Status, descriptor.Digest, strings.TrimSpace(string(message)))
	}

	tmp := dest + ".part"
	_ = os.Remove(tmp)

	file, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create temp blob file: %w", err)
	}

	hasher := sha256.New()
	progressWriter := &countingWriter{onProgress: onProgress}
	written, copyErr := io.Copy(io.MultiWriter(file, hasher, progressWriter), resp.Body)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write blob %s: %w", descriptor.Digest, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close temp blob file: %w", closeErr)
	}

	got := "sha256:" + hex.EncodeToString(hasher.Sum(nil))
	if descriptor.Digest != "" && got != descriptor.Digest {
		_ = os.Remove(tmp)
		return fmt.Errorf("blob digest mismatch: expected %s, got %s", descriptor.Digest, got)
	}
	if descriptor.Size > 0 && written != descriptor.Size {
		_ = os.Remove(tmp)
		return fmt.Errorf("blob size mismatch: expected %d, got %d", descriptor.Size, written)
	}

	if err := fileutil.ReplaceFile(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("move blob into place: %w", err)
	}

	return nil
}

type countingWriter struct {
	written    int64
	lastReport int64
	onProgress func(int64)
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n := len(p)
	w.written += int64(n)
	if w.onProgress != nil {
		const reportStep = 256 * 1024
		if w.written-w.lastReport >= reportStep {
			w.lastReport = w.written
			w.onProgress(w.written)
		}
	}
	return n, nil
}

// VerifyBlobFile checks that a local blob matches the expected descriptor.
func VerifyBlobFile(path string, descriptor Descriptor) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
	}()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat blob file: %w", err)
	}
	if descriptor.Size > 0 && info.Size() != descriptor.Size {
		return fmt.Errorf("blob size mismatch: expected %d, got %d", descriptor.Size, info.Size())
	}

	algorithm, _, err := digestutil.Parse(descriptor.Digest)
	if err != nil {
		return err
	}
	if algorithm != "sha256" {
		return fmt.Errorf("unsupported digest algorithm %q", algorithm)
	}

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return fmt.Errorf("hash blob file: %w", err)
	}

	got := "sha256:" + hex.EncodeToString(hasher.Sum(nil))
	if got != descriptor.Digest {
		return fmt.Errorf("blob digest mismatch: expected %s, got %s", descriptor.Digest, got)
	}

	return nil
}
