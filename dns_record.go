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
// CLOUDFLARE::DNS::Record   native id: {zoneId}/{recordId}
// ---------------------------------------------------------------------------

type dnsRecord struct{}

type dnsProps struct {
	ZoneID   string  `json:"zoneId"`
	Name     string  `json:"name"`
	Type     string  `json:"recordType"`
	Content  string  `json:"content"`
	TTL      int     `json:"ttl"`
	Proxied  *bool   `json:"proxied,omitempty"`
	Priority *int    `json:"priority,omitempty"`
	Comment  *string `json:"comment,omitempty"`
}

type dnsAPI struct {
	ID       string  `json:"id,omitempty"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Content  string  `json:"content"`
	TTL      int     `json:"ttl"`
	Proxied  *bool   `json:"proxied,omitempty"`
	Priority *int    `json:"priority,omitempty"`
	Comment  *string `json:"comment,omitempty"`
}

func (p dnsProps) body() dnsAPI {
	ttl := p.TTL
	if ttl == 0 {
		ttl = 1 // 1 == automatic
	}
	return dnsAPI{Name: p.Name, Type: p.Type, Content: p.Content, TTL: ttl, Proxied: p.Proxied, Priority: p.Priority, Comment: p.Comment}
}

// validate rejects combinations Cloudflare would refuse, before any API call.
func (p dnsProps) validate() error {
	switch p.Type {
	case "MX", "SRV":
		if p.Priority == nil {
			return fmt.Errorf("priority is required for %s records", p.Type)
		}
	}
	if p.Proxied != nil && *p.Proxied {
		switch p.Type {
		case "A", "AAAA", "CNAME":
		default:
			return fmt.Errorf("proxied can only be set for A, AAAA and CNAME records, not %s", p.Type)
		}
	}
	return nil
}

func dnsOut(zoneID string, r dnsAPI) (json.RawMessage, error) {
	return json.Marshal(dnsProps{ZoneID: zoneID, Name: r.Name, Type: r.Type, Content: r.Content, TTL: r.TTL, Proxied: r.Proxied, Priority: r.Priority, Comment: r.Comment})
}

func (dnsRecord) create(ctx context.Context, c *client, _ targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p dnsProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.ZoneID == "" {
		return "", nil, fmt.Errorf("zoneId is required")
	}
	if err := p.validate(); err != nil {
		return "", nil, err
	}
	res, _, err := c.do(ctx, http.MethodPost, "/zones/"+p.ZoneID+"/dns_records", nil, p.body())
	if err != nil {
		return "", nil, err
	}
	var r dnsAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return "", nil, err
	}
	out, err := dnsOut(p.ZoneID, r)
	return p.ZoneID + "/" + r.ID, out, err
}

func (dnsRecord) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	zone, rec, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/zones/"+zone+"/dns_records/"+rec, nil, nil)
	if err != nil {
		return nil, err
	}
	var r dnsAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return nil, err
	}
	return dnsOut(zone, r)
}

func (dnsRecord) update(ctx context.Context, c *client, _ targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	zone, rec, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p dnsProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodPut, "/zones/"+zone+"/dns_records/"+rec, nil, p.body())
	if err != nil {
		return nil, err
	}
	var r dnsAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return nil, err
	}
	return dnsOut(zone, r)
}

func (dnsRecord) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	zone, rec, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/zones/"+zone+"/dns_records/"+rec, nil, nil)
	return err
}

// list walks every zone visible to the token (optionally limited to the target's
// accountId, or a single zoneId) and returns {zoneId}/{recordId} for each record.
func (dnsRecord) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	zones := []string{}
	if tc.ZoneID != "" {
		zones = append(zones, tc.ZoneID)
	} else {
		q := url.Values{}
		if tc.AccountID != "" {
			q.Set("account.id", tc.AccountID)
		}
		err := c.listAll(ctx, "/zones", q, func(raw json.RawMessage) error {
			var page []struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return err
			}
			for _, z := range page {
				zones = append(zones, z.ID)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	ids := []string{}
	for _, z := range zones {
		err := c.listAll(ctx, "/zones/"+z+"/dns_records", nil, func(raw json.RawMessage) error {
			var page []dnsAPI
			if err := json.Unmarshal(raw, &page); err != nil {
				return err
			}
			for _, r := range page {
				ids = append(ids, z+"/"+r.ID)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return ids, nil
}
