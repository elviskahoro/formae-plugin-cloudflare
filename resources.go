// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"net/http"
	"net/url"
	"strings"

	"github.com/platform-engineering-labs/formae/pkg/plugin/resource"
)

const (
	typeDNSRecord = "CLOUDFLARE::DNS::Record"
	typeKVNS      = "CLOUDFLARE::KV::Namespace"
	typeZone      = "CLOUDFLARE::DNS::Zone"
)

// provisioner is the per-resource-type contract.
type provisioner interface {
	create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (nativeID string, out json.RawMessage, err error)
	read(ctx context.Context, c *client, tc targetConfig, nativeID string) (json.RawMessage, error)
	update(ctx context.Context, c *client, tc targetConfig, nativeID string, desired json.RawMessage) (json.RawMessage, error)
	delete(ctx context.Context, c *client, tc targetConfig, nativeID string) error
	list(ctx context.Context, c *client, tc targetConfig) ([]string, error)
}

var provisioners = map[string]provisioner{
	typeDNSRecord: dnsRecord{},
	typeKVNS:      kvNamespace{},
	typeZone:      zone{},
}

func splitID(id string) (string, string, error) {
	p := strings.SplitN(id, "/", 2)
	if len(p) != 2 || p[0] == "" || p[1] == "" {
		return "", "", fmt.Errorf("native id must be {parentId}/{id}, got %q", id)
	}
	return p[0], p[1], nil
}

func errCode(err error) resource.OperationErrorCode {
	var ae *apiError
	if !asAPIError(err, &ae) {
		return resource.OperationErrorCodeNetworkFailure
	}
	switch {
	case ae.Status == http.StatusNotFound:
		return resource.OperationErrorCodeNotFound
	case ae.Status == http.StatusUnauthorized:
		return resource.OperationErrorCodeInvalidCredentials
	case ae.Status == http.StatusForbidden:
		return resource.OperationErrorCodeAccessDenied
	case ae.Status == http.StatusConflict:
		return resource.OperationErrorCodeAlreadyExists
	case ae.Status == http.StatusTooManyRequests:
		return resource.OperationErrorCodeThrottling
	case ae.Status >= 500:
		return resource.OperationErrorCodeServiceInternalError
	default:
		return resource.OperationErrorCodeInvalidRequest
	}
}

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
