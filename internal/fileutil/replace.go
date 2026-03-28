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
	"fmt"
	"os"
	"path/filepath"
)

var (
	createTempFile = os.CreateTemp
	removeFile     = os.Remove
	renameFile     = os.Rename
	statFile       = os.Stat
)

// ReplaceFile moves tmp into path while preserving the previous file on replacement failure.
func ReplaceFile(tmp string, path string) error {
	if err := renameFile(tmp, path); err == nil {
		return nil
	} else {
		info, statErr := statFile(path)
		if statErr != nil {
			return fmt.Errorf("replace %s: %w", path, err)
		}
		if info.IsDir() {
			return fmt.Errorf("replace %s: %w", path, err)
		}

		backupPath, err := reserveBackupPath(path)
		if err != nil {
			return fmt.Errorf("replace %s: reserve backup path: %w", path, err)
		}
		if err := renameFile(path, backupPath); err != nil {
			return fmt.Errorf("replace %s: %w", path, err)
		}
		if err := renameFile(tmp, path); err != nil {
			restoreErr := renameFile(backupPath, path)
			if restoreErr != nil {
				return fmt.Errorf("replace %s: %v (restore backup: %w)", path, err, restoreErr)
			}
			return fmt.Errorf("replace %s: %w", path, err)
		}
		_ = removeFile(backupPath)
	}

	return nil
}

func reserveBackupPath(path string) (string, error) {
	file, err := createTempFile(filepath.Dir(path), filepath.Base(path)+".bak-*")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		return "", err
	}
	if err := removeFile(name); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return name, nil
}
