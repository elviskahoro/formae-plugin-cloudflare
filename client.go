// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.cloudflare.com/client/v4"

// apiError is a non-success Cloudflare API response.
type apiError struct {
	Status   int
	Messages []string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("cloudflare api: http %d: %s", e.Status, strings.Join(e.Messages, "; "))
}

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// client is a minimal Cloudflare v4 API client.
type client struct {
	baseURL string
	token   string
	http    *http.Client
}

func newClient(baseURL, token string) *client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

type envelope struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo struct {
		Page       int `json:"page"`
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

// do performs a request and returns the raw "result" plus pagination info.
func (c *client) do(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, *envelope, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	var env envelope
	jsonErr := json.Unmarshal(raw, &env)
	if resp.StatusCode >= 300 || (jsonErr == nil && !env.Success) {
		ae := &apiError{Status: resp.StatusCode}
		for _, e := range env.Errors {
			ae.Messages = append(ae.Messages, fmt.Sprintf("%d: %s", e.Code, e.Message))
		}
		if len(ae.Messages) == 0 {
			ae.Messages = []string{strings.TrimSpace(string(raw))}
		}
		return nil, nil, ae
	}
	if jsonErr != nil {
		return nil, nil, fmt.Errorf("decode response: %w", jsonErr)
	}
	return env.Result, &env, nil
}

// listAll walks every page of a list endpoint, passing each page's raw result to fn.
func (c *client) listAll(ctx context.Context, path string, query url.Values, fn func(json.RawMessage) error) error {
	if query == nil {
		query = url.Values{}
	}
	query.Set("per_page", "100")
	for page := 1; ; page++ {
		query.Set("page", fmt.Sprint(page))
		res, env, err := c.do(ctx, http.MethodGet, path, query, nil)
		if err != nil {
			return err
		}
		if err := fn(res); err != nil {
			return err
		}
		if env.ResultInfo.TotalPages == 0 || page >= env.ResultInfo.TotalPages {
			return nil
		}
	}
}
