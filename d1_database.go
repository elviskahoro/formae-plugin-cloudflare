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
// CLOUDFLARE::D1::Database   native id: {accountId}/{databaseUuid}
// ---------------------------------------------------------------------------

type d1Database struct{}

type d1Props struct {
	AccountID       string `json:"accountId,omitempty"`
	Name            string `json:"name"`
	ReadReplication string `json:"readReplication,omitempty"`
}

type d1API struct {
	UUID            string `json:"uuid"`
	Name            string `json:"name"`
	ReadReplication struct {
		Mode string `json:"mode"`
	} `json:"read_replication"`
}

func d1Out(acct string, d d1API) (json.RawMessage, error) {
	mode := d.ReadReplication.Mode
	if mode == "" {
		mode = "disabled"
	}
	return json.Marshal(d1Props{AccountID: acct, Name: d.Name, ReadReplication: mode})
}

func (d1Database) setReplication(ctx context.Context, c *client, acct, uuid, mode string) (d1API, error) {
	var d d1API
	res, _, err := c.do(ctx, http.MethodPatch, "/accounts/"+acct+"/d1/database/"+uuid, nil,
		map[string]any{"read_replication": map[string]string{"mode": mode}})
	if err != nil {
		return d, err
	}
	err = json.Unmarshal(res, &d)
	return d, err
}

func (db d1Database) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p d1Props
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	res, _, err := c.do(ctx, http.MethodPost, "/accounts/"+p.AccountID+"/d1/database", nil, map[string]string{"name": p.Name})
	if err != nil {
		return "", nil, err
	}
	var d d1API
	if err := json.Unmarshal(res, &d); err != nil {
		return "", nil, err
	}
	id := p.AccountID + "/" + d.UUID
	if p.ReadReplication != "" && p.ReadReplication != d.ReadReplication.Mode {
		if d, err = db.setReplication(ctx, c, p.AccountID, d.UUID, p.ReadReplication); err != nil {
			return id, nil, err
		}
	}
	out, err := d1Out(p.AccountID, d)
	return id, out, err
}

func (d1Database) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	acct, uuid, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/d1/database/"+uuid, nil, nil)
	if err != nil {
		return nil, err
	}
	var d d1API
	if err := json.Unmarshal(res, &d); err != nil {
		return nil, err
	}
	return d1Out(acct, d)
}

// update changes read replication, the only mutable property.
func (db d1Database) update(ctx context.Context, c *client, tc targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	acct, uuid, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p d1Props
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	if p.ReadReplication == "" {
		return db.read(ctx, c, tc, id)
	}
	d, err := db.setReplication(ctx, c, acct, uuid, p.ReadReplication)
	if err != nil {
		return nil, err
	}
	return d1Out(acct, d)
}

func (d1Database) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	acct, uuid, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/accounts/"+acct+"/d1/database/"+uuid, nil, nil)
	return err
}

func (d1Database) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	if tc.AccountID == "" {
		return nil, fmt.Errorf("target config accountId is required to list D1 databases")
	}
	ids := []string{}
	err := c.listAll(ctx, "/accounts/"+tc.AccountID+"/d1/database", nil, func(raw json.RawMessage) error {
		var page []d1API
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		for _, d := range page {
			ids = append(ids, tc.AccountID+"/"+d.UUID)
		}
		return nil
	})
	return ids, err
}
