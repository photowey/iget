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

package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRunShowsHelpOnSuccess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestRunHelper")
	cmd.Env = append(os.Environ(),
		"IGET_TEST_RUN_HELPER=1",
		"IGET_TEST_RUN_MODE=success",
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CombinedOutput() error = %v, output = %s", err, string(output))
	}
	if !strings.Contains(string(output), "Usage:") {
		t.Fatalf("expected help output, got: %s", string(output))
	}
}

func TestRunPrintsFailureAndExitsOne(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestRunHelper")
	cmd.Env = append(os.Environ(),
		"IGET_TEST_RUN_HELPER=1",
		"IGET_TEST_RUN_MODE=fail",
	)

	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("CombinedOutput() error = nil, want exit error; output = %s", string(output))
	}

	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("error type = %T, want *exec.ExitError", err)
	}
	if exitErr.ExitCode() != 1 {
		t.Fatalf("exit code = %d, want 1", exitErr.ExitCode())
	}
	if !strings.Contains(string(output), "iget failed:") {
		t.Fatalf("expected failure prefix, got: %s", string(output))
	}
}

func TestRunHelper(t *testing.T) {
	if os.Getenv("IGET_TEST_RUN_HELPER") != "1" {
		return
	}

	switch os.Getenv("IGET_TEST_RUN_MODE") {
	case "success":
		os.Args = []string{"iget"}
	case "fail":
		os.Args = []string{"iget", "pull"}
	default:
		t.Fatalf("unexpected helper mode: %s", os.Getenv("IGET_TEST_RUN_MODE"))
	}

	Run()
}
