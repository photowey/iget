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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) doAuthorized(
	ctx context.Context,
	repository string,
	method string,
	requestURL string,
	headers map[string]string,
) (*http.Response, error) {
	var lastErr error

	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.getToken(ctx, repository, attempt > 0)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, method, requestURL, nil)
		if err != nil {
			return nil, err
		}
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusUnauthorized {
			return resp, nil
		}

		message, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		lastErr = fmt.Errorf("authorization rejected: %s", strings.TrimSpace(string(message)))
		c.clearToken(repository)
	}

	if lastErr == nil {
		lastErr = errors.New("authorization failed")
	}
	return nil, lastErr
}

func (c *Client) getToken(ctx context.Context, repository string, forceRefresh bool) (string, error) {
	if !forceRefresh {
		c.mu.Lock()
		token, ok := c.tokens[repository]
		c.mu.Unlock()
		if ok {
			return token, nil
		}
	}

	values := url.Values{}
	values.Set("service", "registry.docker.io")
	values.Set("scope", fmt.Sprintf("repository:%s:pull", repository))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, AuthURL+"?"+values.Encode(), nil)
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request token: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("token service returned %s: %s", resp.Status, strings.TrimSpace(string(message)))
	}

	var tokenResp tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("decode token response: %w", err)
	}

	token := tokenResp.Token
	if token == "" {
		token = tokenResp.AccessToken
	}
	if token == "" {
		return "", errors.New("token response did not contain a bearer token")
	}

	c.mu.Lock()
	c.tokens[repository] = token
	c.mu.Unlock()

	return token, nil
}

func (c *Client) clearToken(repository string) {
	c.mu.Lock()
	delete(c.tokens, repository)
	c.mu.Unlock()
}
