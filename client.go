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
	"strconv"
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
	backoff time.Duration // base delay for exponential backoff
}

func newClient(baseURL, token string) *client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second},
		backoff: time.Second,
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
		Page       int    `json:"page"`
		TotalPages int    `json:"total_pages"`
		Cursor     string `json:"cursor"`
	} `json:"result_info"`
}

const maxAttempts = 5

// retryDelay returns how long to wait before retrying attempt (0-based), honouring Retry-After.
func (c *client) retryDelay(attempt int, h http.Header) time.Duration {
	if ra := h.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
		if t, err := http.ParseTime(ra); err == nil {
			if d := time.Until(t); d > 0 {
				return d
			}
			return 0
		}
	}
	return c.backoff << attempt
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// do performs a request and returns the raw "result" plus pagination info.
// 429 and 5xx responses (and transport errors on idempotent methods) are retried with backoff.
func (c *client) do(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, *envelope, error) {
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		payload = b
	}
	return c.doBody(ctx, method, path, query, payload, "application/json", nil)
}

// doBody is do with a pre-encoded payload and explicit content type (e.g. multipart).
func (c *client) doBody(ctx context.Context, method, path string, query url.Values, payload []byte, contentType string, extra http.Header) (json.RawMessage, *envelope, error) {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	for attempt := 0; ; attempt++ {
		var rdr io.Reader
		if payload != nil {
			rdr = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rdr)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		for k, v := range extra {
			req.Header[k] = v
		}
		if payload != nil {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := c.http.Do(req)
		var delay time.Duration
		if err != nil {
			if method != http.MethodGet || attempt+1 >= maxAttempts || ctx.Err() != nil {
				return nil, nil, err
			}
			delay = c.backoff << attempt
		} else {
			raw, rerr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if retryable(resp.StatusCode) && attempt+1 < maxAttempts {
				delay = c.retryDelay(attempt, resp.Header)
			} else {
				if rerr != nil {
					return nil, nil, rerr
				}
				return parseResponse(resp.StatusCode, raw)
			}
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

func parseResponse(status int, raw []byte) (json.RawMessage, *envelope, error) {
	var env envelope
	jsonErr := json.Unmarshal(raw, &env)
	if status >= 300 || (jsonErr == nil && !env.Success) {
		ae := &apiError{Status: status}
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

// getText fetches an endpoint that returns a raw (non-envelope) body, such as Workers script content.
func (c *client) getText(ctx context.Context, path string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode >= 300 {
		_, _, perr := parseResponse(resp.StatusCode, raw)
		return "", "", perr
	}
	return string(raw), resp.Header.Get("Content-Type"), nil
}
