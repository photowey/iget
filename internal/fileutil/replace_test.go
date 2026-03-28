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

package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFileReplacesDestination(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "target")
	tmp := filepath.Join(root, "target.part")

	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	if err := os.WriteFile(tmp, []byte("new"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", tmp, err)
	}

	if err := ReplaceFile(tmp, path); err != nil {
		t.Fatalf("ReplaceFile() error = %v", err)
	}

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if string(payload) != "new" {
		t.Fatalf("payload = %q, want %q", string(payload), "new")
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("tmp file still exists, stat err = %v", err)
	}
}

func TestReplaceFileRestoresOriginalWhenSecondRenameFails(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "target")
	tmp := filepath.Join(root, "target.part")

	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	if err := os.WriteFile(tmp, []byte("new"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", tmp, err)
	}

	originalRename := renameFile
	t.Cleanup(func() {
		renameFile = originalRename
	})

	var renameCalls int
	renameFile = func(oldpath string, newpath string) error {
		renameCalls++
		switch renameCalls {
		case 1:
			return errors.New("simulated replace failure")
		case 2:
			return originalRename(oldpath, newpath)
		case 3:
			return errors.New("simulated second rename failure")
		case 4:
			return originalRename(oldpath, newpath)
		default:
			return originalRename(oldpath, newpath)
		}
	}

	if err := ReplaceFile(tmp, path); err == nil {
		t.Fatal("ReplaceFile() error = nil, want rename failure")
	}

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if string(payload) != "old" {
		t.Fatalf("payload = %q, want %q", string(payload), "old")
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatalf("Stat(%s) error = %v", tmp, err)
	}
}
