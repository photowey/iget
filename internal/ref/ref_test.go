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

package ref

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		repository string
		tag        string
	}{
		{
			name:       "official image defaults to library namespace and latest tag",
			input:      "ubuntu",
			repository: "library/ubuntu",
			tag:        "latest",
		},
		{
			name:       "supports docker hub prefix and colon tag",
			input:      "docker.io/library/busybox:1.36",
			repository: "library/busybox",
			tag:        "1.36",
		},
		{
			name:       "keeps dots in repository names",
			input:      "photowey/iget.v1",
			repository: "photowey/iget.v1",
			tag:        "latest",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, err := Parse(tt.input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if ref.Repository != tt.repository {
				t.Fatalf("repository = %s, want %s", ref.Repository, tt.repository)
			}
			if ref.Tag != tt.tag {
				t.Fatalf("tag = %s, want %s", ref.Tag, tt.tag)
			}
		})
	}
}

func TestParseRejectsDigestReference(t *testing.T) {
	if _, err := Parse("busybox@sha256:abc"); err == nil {
		t.Fatal("expected Parse() to reject digest references")
	}
}

func TestParseRejectsInvalidReferences(t *testing.T) {
	cases := []string{
		"",
		" ",
		"busybox:",
		"/",
		"../evil",
	}

	for _, input := range cases {
		if _, err := Parse(input); err == nil {
			t.Fatalf("Parse(%q) error = nil, want invalid reference error", input)
		}
	}
}

func TestParseSupportsRegistryPrefixesAndStringForms(t *testing.T) {
	ref, err := Parse("https://registry-1.docker.io/library/busybox:1.36")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if ref.RepositoryTag() != "library/busybox:1.36" {
		t.Fatalf("RepositoryTag() = %q, want library/busybox:1.36", ref.RepositoryTag())
	}
	if ref.String() != "registry-1.docker.io/library/busybox:1.36" {
		t.Fatalf("String() = %q, want registry-1.docker.io/library/busybox:1.36", ref.String())
	}
}
