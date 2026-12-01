// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// ---------------------------------------------------------------------------
// CLOUDFLARE::R2::Bucket   native id: {accountId}/{bucketName}
// ---------------------------------------------------------------------------

type r2Bucket struct{}

type r2Props struct {
	AccountID    string `json:"accountId,omitempty"`
	Name         string `json:"name"`
	StorageClass string `json:"storageClass,omitempty"`
}

type r2API struct {
	Name         string `json:"name"`
	StorageClass string `json:"storage_class"`
}

func r2Out(acct string, b r2API) (json.RawMessage, error) {
	sc := b.StorageClass
	if sc == "" {
		sc = "Standard"
	}
	return json.Marshal(r2Props{AccountID: acct, Name: b.Name, StorageClass: sc})
}

func (r2Bucket) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p r2Props
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	body := map[string]string{"name": p.Name}
	if p.StorageClass != "" {
		body["storageClass"] = p.StorageClass
	}
	res, _, err := c.do(ctx, http.MethodPost, "/accounts/"+p.AccountID+"/r2/buckets", nil, body)
	if err != nil {
		return "", nil, err
	}
	var b r2API
	if err := json.Unmarshal(res, &b); err != nil {
		return "", nil, err
	}
	out, err := r2Out(p.AccountID, b)
	return p.AccountID + "/" + b.Name, out, err
}

func (r2Bucket) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	acct, name, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/r2/buckets/"+name, nil, nil)
	if err != nil {
		return nil, err
	}
	var b r2API
	if err := json.Unmarshal(res, &b); err != nil {
		return nil, err
	}
	return r2Out(acct, b)
}

// update changes the default storage class, the only mutable property.
func (r r2Bucket) update(ctx context.Context, c *client, tc targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	acct, name, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p r2Props
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	if p.StorageClass != "" {
		hdr := http.Header{"Cf-R2-Storage-Class": {p.StorageClass}}
		if _, _, err := c.doBody(ctx, http.MethodPatch, "/accounts/"+acct+"/r2/buckets/"+name, nil, []byte("{}"), "application/json", hdr); err != nil {
			return nil, err
		}
	}
	return r.read(ctx, c, tc, id)
}

// delete fails (409) if the bucket still holds objects; that is intentional.
func (r2Bucket) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	acct, name, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/accounts/"+acct+"/r2/buckets/"+name, nil, nil)
	return err
}

func (r2Bucket) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	if tc.AccountID == "" {
		return nil, fmt.Errorf("target config accountId is required to list R2 buckets")
	}
	ids := []string{}
	cursor := ""
	for {
		q := url.Values{"per_page": {"1000"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		res, env, err := c.do(ctx, http.MethodGet, "/accounts/"+tc.AccountID+"/r2/buckets", q, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Buckets []r2API `json:"buckets"`
		}
		if err := json.Unmarshal(res, &page); err != nil {
			return nil, err
		}
		for _, b := range page.Buckets {
			ids = append(ids, tc.AccountID+"/"+b.Name)
		}
		if env.ResultInfo.Cursor == "" || len(page.Buckets) == 0 {
			return ids, nil
		}
		cursor = env.ResultInfo.Cursor
	}
}
