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
// CLOUDFLARE::WAF::CustomRuleset   native id: {zoneId}/{rulesetId}
//
// A zone's custom firewall rules (phase http_request_firewall_custom). Cloudflare
// allows one such ruleset per zone.
// ---------------------------------------------------------------------------

const wafPhase = "http_request_firewall_custom"

type wafRuleset struct{}

type wafRule struct {
	Description string `json:"description"`
	Expression  string `json:"expression"`
	Action      string `json:"action"`
	Enabled     bool   `json:"enabled"`
}

type wafProps struct {
	ZoneID string    `json:"zoneId"`
	Name   string    `json:"name"`
	Rules  []wafRule `json:"rules"`
}

type wafAPI struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Kind  string    `json:"kind"`
	Phase string    `json:"phase"`
	Rules []wafRule `json:"rules"`
}

func wafOut(zone string, r wafAPI) (json.RawMessage, error) {
	if r.Rules == nil {
		r.Rules = []wafRule{}
	}
	return json.Marshal(wafProps{ZoneID: zone, Name: r.Name, Rules: r.Rules})
}

func (p wafProps) rulesOrEmpty() []wafRule {
	if p.Rules == nil {
		return []wafRule{}
	}
	return p.Rules
}

func (wafRuleset) create(ctx context.Context, c *client, _ targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p wafProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.ZoneID == "" {
		return "", nil, fmt.Errorf("zoneId is required")
	}
	body := map[string]any{"name": p.Name, "kind": "zone", "phase": wafPhase, "rules": p.rulesOrEmpty()}
	res, _, err := c.do(ctx, http.MethodPost, "/zones/"+p.ZoneID+"/rulesets", nil, body)
	if err != nil {
		return "", nil, err
	}
	var r wafAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return "", nil, err
	}
	out, err := wafOut(p.ZoneID, r)
	return p.ZoneID + "/" + r.ID, out, err
}

func (wafRuleset) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	zone, rs, err := splitID(id)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/zones/"+zone+"/rulesets/"+rs, nil, nil)
	if err != nil {
		return nil, err
	}
	var r wafAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return nil, err
	}
	return wafOut(zone, r)
}

func (wafRuleset) update(ctx context.Context, c *client, _ targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	zone, rs, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p wafProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodPut, "/zones/"+zone+"/rulesets/"+rs, nil, map[string]any{"name": p.Name, "rules": p.rulesOrEmpty()})
	if err != nil {
		return nil, err
	}
	var r wafAPI
	if err := json.Unmarshal(res, &r); err != nil {
		return nil, err
	}
	return wafOut(zone, r)
}

func (wafRuleset) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	zone, rs, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/zones/"+zone+"/rulesets/"+rs, nil, nil)
	return err
}

func (wafRuleset) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	zones := []string{tc.ZoneID}
	if tc.ZoneID == "" {
		var err error
		if zones, err = (zone{}).zoneIDs(ctx, c, tc); err != nil {
			return nil, err
		}
	}
	ids := []string{}
	for _, z := range zones {
		res, _, err := c.do(ctx, http.MethodGet, "/zones/"+z+"/rulesets", nil, nil)
		if err != nil {
			return nil, err
		}
		var rs []wafAPI
		if err := json.Unmarshal(res, &rs); err != nil {
			return nil, err
		}
		for _, r := range rs {
			if r.Kind == "zone" && r.Phase == wafPhase {
				ids = append(ids, z+"/"+r.ID)
			}
		}
	}
	return ids, nil
}
