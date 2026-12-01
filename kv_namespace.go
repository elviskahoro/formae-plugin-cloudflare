// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// ---------------------------------------------------------------------------
// CLOUDFLARE::KV::Namespace   native id: {accountId}/{namespaceId}
// ---------------------------------------------------------------------------

type kvNamespace struct{}

type kvProps struct {
	AccountID string `json:"accountId"`
	Title     string `json:"title"`
}

type kvAPI struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (kvNamespace) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p kvProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	res, _, err := c.do(ctx, http.MethodPost, "/accounts/"+p.AccountID+"/storage/kv/namespaces", nil, map[string]string{"title": p.Title})
	if err != nil {
		return "", nil, err
	}
	var n kvAPI
	if err := json.Unmarshal(res, &n); err != nil {
		return "", nil, err
	}
	out, _ := json.Marshal(kvProps{AccountID: p.AccountID, Title: n.Title})
	return p.AccountID + "/" + n.ID, out, nil
}

func (kvNamespace) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	acct, ns, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/storage/kv/namespaces/"+ns, nil, nil)
	if err != nil {
		return nil, err
	}
	var n kvAPI
	if err := json.Unmarshal(res, &n); err != nil {
		return nil, err
	}
	return json.Marshal(kvProps{AccountID: acct, Title: n.Title})
}

func (kvNamespace) update(ctx context.Context, c *client, _ targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	acct, ns, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p kvProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	if _, _, err := c.do(ctx, http.MethodPut, "/accounts/"+acct+"/storage/kv/namespaces/"+ns, nil, map[string]string{"title": p.Title}); err != nil {
		return nil, err
	}
	return json.Marshal(kvProps{AccountID: acct, Title: p.Title})
}

func (kvNamespace) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	acct, ns, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/accounts/"+acct+"/storage/kv/namespaces/"+ns, nil, nil)
	return err
}

func (kvNamespace) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	if tc.AccountID == "" {
		return nil, fmt.Errorf("target config accountId is required to list KV namespaces")
	}
	ids := []string{}
	err := c.listAll(ctx, "/accounts/"+tc.AccountID+"/storage/kv/namespaces", nil, func(raw json.RawMessage) error {
		var page []kvAPI
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		for _, n := range page {
			ids = append(ids, tc.AccountID+"/"+n.ID)
		}
		return nil
	})
	return ids, err
}
