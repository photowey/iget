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
	"net/http"
	"sync"
	"time"
)

// Client talks to Docker Hub for tokens, manifests, and blobs.
type Client struct {
	httpClient *http.Client

	mu     sync.Mutex
	tokens map[string]string
}

type tokenResponse struct {
	Token       string `json:"token"`
	AccessToken string `json:"access_token"`
}

// NewClient creates a Docker Hub client with a default timeout when none is provided.
func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{
		httpClient: httpClient,
		tokens:     make(map[string]string),
	}
}
