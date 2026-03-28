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

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

const (
	defaultRegistry  = "registry-1.docker.io"
	defaultNamespace = "library"
	defaultTag       = "latest"
)

// Reference is a normalized Docker image reference.
type Reference struct {
	Original   string
	Registry   string
	Repository string
	Tag        string
}

// Parse normalizes a Docker-style image reference into its structured parts.
func Parse(raw string) (Reference, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Reference{}, errors.New("image reference is required")
	}
	if strings.Contains(value, "@") {
		return Reference{}, fmt.Errorf("digest references are not supported yet: %q", raw)
	}

	value = strings.TrimPrefix(value, "https://")
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimPrefix(value, "docker.io/")
	value = strings.TrimPrefix(value, "registry-1.docker.io/")

	repository := value
	tag := defaultTag

	lastSlash := strings.LastIndex(repository, "/")
	tail := repository[lastSlash+1:]

	if idx := strings.LastIndex(tail, ":"); idx >= 0 {
		repository = repository[:lastSlash+1] + tail[:idx]
		tag = tail[idx+1:]
	}

	repository = path.Clean(strings.Trim(repository, "/"))
	if repository == "." || repository == "" {
		return Reference{}, fmt.Errorf("invalid repository in %q", raw)
	}
	if strings.HasPrefix(repository, "../") {
		return Reference{}, fmt.Errorf("invalid repository in %q", raw)
	}
	if tag == "" {
		return Reference{}, fmt.Errorf("invalid tag in %q", raw)
	}

	if !strings.Contains(repository, "/") {
		repository = defaultNamespace + "/" + repository
	}

	for _, segment := range strings.Split(repository, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return Reference{}, fmt.Errorf("invalid repository segment in %q", raw)
		}
	}

	return Reference{
		Original:   raw,
		Registry:   defaultRegistry,
		Repository: repository,
		Tag:        tag,
	}, nil
}

// RepositoryTag returns the normalized repository:tag form.
func (r Reference) RepositoryTag() string {
	return fmt.Sprintf("%s:%s", r.Repository, r.Tag)
}

// String returns the fully qualified registry/repository:tag form.
func (r Reference) String() string {
	return fmt.Sprintf("%s/%s:%s", r.Registry, r.Repository, r.Tag)
}
