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
	"os"
)

// ---------------------------------------------------------------------------
// CLOUDFLARE::DNS::Zone   native id: {accountId}/{zoneId}
// ---------------------------------------------------------------------------

// allowZoneDeleteEnv must be "true" for the plugin to delete a zone. Deleting a
// zone removes all of its DNS records and cannot be undone.
const allowZoneDeleteEnv = "CLOUDFLARE_ALLOW_ZONE_DELETE"

type zone struct{}

type zoneProps struct {
	AccountID string `json:"accountId,omitempty"`
	Name      string `json:"name"`
	ZoneType  string `json:"zoneType,omitempty"`
	Paused    bool   `json:"paused"`
}

type zoneAPI struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Paused  bool   `json:"paused"`
	Account struct {
		ID string `json:"id"`
	} `json:"account"`
}

func zoneOut(z zoneAPI) (json.RawMessage, error) {
	return json.Marshal(zoneProps{AccountID: z.Account.ID, Name: z.Name, ZoneType: z.Type, Paused: z.Paused})
}

func (zone) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p zoneProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	if p.ZoneType == "" {
		p.ZoneType = "full"
	}
	body := map[string]any{"name": p.Name, "type": p.ZoneType, "account": map[string]string{"id": p.AccountID}}
	res, _, err := c.do(ctx, http.MethodPost, "/zones", nil, body)
	if err != nil {
		return "", nil, err
	}
	var z zoneAPI
	if err := json.Unmarshal(res, &z); err != nil {
		return "", nil, err
	}
	id := p.AccountID + "/" + z.ID
	if p.Paused {
		// Zones are created active; pausing is a follow-up edit.
		if _, _, err := c.do(ctx, http.MethodPatch, "/zones/"+z.ID, nil, map[string]bool{"paused": true}); err != nil {
			return id, nil, err
		}
		z.Paused = true
	}
	if z.Account.ID == "" {
		z.Account.ID = p.AccountID
	}
	out, err := zoneOut(z)
	return id, out, err
}

func (zone) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	_, zid, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/zones/"+zid, nil, nil)
	if err != nil {
		return nil, err
	}
	var z zoneAPI
	if err := json.Unmarshal(res, &z); err != nil {
		return nil, err
	}
	return zoneOut(z)
}

func (zone) update(ctx context.Context, c *client, _ targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	_, zid, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p zoneProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodPatch, "/zones/"+zid, nil, map[string]bool{"paused": p.Paused})
	if err != nil {
		return nil, err
	}
	var z zoneAPI
	if err := json.Unmarshal(res, &z); err != nil {
		return nil, err
	}
	return zoneOut(z)
}

func (zone) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	if os.Getenv(allowZoneDeleteEnv) != "true" {
		return fmt.Errorf("refusing to delete zone %s: deleting a zone destroys all its DNS records; set %s=true to allow it", id, allowZoneDeleteEnv)
	}
	_, zid, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/zones/"+zid, nil, nil)
	return err
}

func (zone) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	q := url.Values{}
	if tc.AccountID != "" {
		q.Set("account.id", tc.AccountID)
	}
	ids := []string{}
	err := c.listAll(ctx, "/zones", q, func(raw json.RawMessage) error {
		var page []zoneAPI
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		for _, z := range page {
			acct := z.Account.ID
			if acct == "" {
				acct = tc.AccountID
			}
			ids = append(ids, acct+"/"+z.ID)
		}
		return nil
	})
	return ids, err
}

// zoneIDs returns the ids of every zone visible to the token (scoped to the
// target's accountId when set).
func (zone) zoneIDs(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	q := url.Values{}
	if tc.AccountID != "" {
		q.Set("account.id", tc.AccountID)
	}
	ids := []string{}
	err := c.listAll(ctx, "/zones", q, func(raw json.RawMessage) error {
		var page []zoneAPI
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		for _, z := range page {
			ids = append(ids, z.ID)
		}
		return nil
	})
	return ids, err
}
