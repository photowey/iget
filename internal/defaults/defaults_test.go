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

package defaults

import (
	"testing"
)

func TestPullConcurrency(t *testing.T) {
	originalNumCPU := numCPU
	t.Cleanup(func() {
		numCPU = originalNumCPU
	})

	numCPU = func() int { return 4 }
	if got := PullConcurrency(); got != 8 {
		t.Fatalf("PullConcurrency() = %d, want 8 when cores < 8", got)
	}

	numCPU = func() int { return 12 }
	if got := PullConcurrency(); got != 12 {
		t.Fatalf("PullConcurrency() = %d, want 12 when cores >= 8", got)
	}
}
