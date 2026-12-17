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
// NET::Containers::Application   native id: {accountId}/{applicationId}
//
// A scheduler-backed Containers application linked to a Durable Object
// namespace (the shape `wrangler deploy` creates). The image must already be in
// Cloudflare's registry (`wrangler containers push`); this resource never
// builds or pushes images.
// ---------------------------------------------------------------------------

type containersApplication struct{}

type containerProps struct {
	AccountID                string `json:"accountId,omitempty"`
	Name                     string `json:"name"`
	Image                    string `json:"image"`
	InstanceType             string `json:"instanceType,omitempty"`
	MaxInstances             int    `json:"maxInstances,omitempty"`
	DurableObjectNamespaceID string `json:"durableObjectNamespaceId"`
}

const defaultInstanceType = "standard-1"

// instanceTypes maps an instance type to its (vCPU, MiB) as the API reports them.
var instanceTypes = map[string][2]float64{
	"lite":       {0.0625, 256},
	"basic":      {0.25, 1024},
	"standard-1": {0.5, 4096},
	"standard-2": {1, 6144},
	"standard-3": {2, 8192},
	"standard-4": {4, 12288},
}

func instanceTypeOf(vcpu, memMiB float64) string {
	for name, v := range instanceTypes {
		if v[0] == vcpu && v[1] == memMiB {
			return name
		}
	}
	return ""
}

type containerAPI struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	MaxInstances  int    `json:"max_instances"`
	Configuration struct {
		Image     string  `json:"image"`
		VCPU      float64 `json:"vcpu"`
		MemoryMiB float64 `json:"memory_mib"`
	} `json:"configuration"`
	DurableObjects struct {
		NamespaceID string `json:"namespace_id"`
	} `json:"durable_objects"`
}

func containerOut(acct string, a containerAPI) (json.RawMessage, error) {
	return json.Marshal(containerProps{
		AccountID:                acct,
		Name:                     a.Name,
		Image:                    a.Configuration.Image,
		InstanceType:             instanceTypeOf(a.Configuration.VCPU, a.Configuration.MemoryMiB),
		MaxInstances:             a.MaxInstances,
		DurableObjectNamespaceID: a.DurableObjects.NamespaceID,
	})
}

func (containersApplication) get(ctx context.Context, c *client, acct, id string) (containerAPI, error) {
	var a containerAPI
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/containers/applications/"+id, nil, nil)
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(res, &a)
	return a, err
}

func (ca containersApplication) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p containerProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	if p.Name == "" || p.Image == "" || p.DurableObjectNamespaceID == "" {
		return "", nil, fmt.Errorf("name, image and durableObjectNamespaceId are required")
	}
	if p.InstanceType == "" {
		p.InstanceType = defaultInstanceType
	}
	if _, ok := instanceTypes[p.InstanceType]; !ok {
		return "", nil, fmt.Errorf("unknown instanceType %q", p.InstanceType)
	}
	if p.MaxInstances <= 0 {
		p.MaxInstances = 1
	}
	body := map[string]any{
		"name":             p.Name,
		"scheduling_policy": "default",
		"instances":        0,
		"max_instances":    p.MaxInstances,
		"configuration":    map[string]any{"image": p.Image, "instance_type": p.InstanceType},
		"durable_objects":  map[string]any{"namespace_id": p.DurableObjectNamespaceID},
		// Same placement tiers wrangler sets; without them instances stay in "scheduling".
		"constraints": map[string]any{"tiers": []int{1, 2}},
	}
	res, _, err := c.do(ctx, http.MethodPost, "/accounts/"+p.AccountID+"/containers/applications", nil, body)
	if err != nil {
		return "", nil, err
	}
	var a containerAPI
	if err := json.Unmarshal(res, &a); err != nil {
		return "", nil, err
	}
	out, err := containerOut(p.AccountID, a)
	return p.AccountID + "/" + a.ID, out, err
}

func (ca containersApplication) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	acct, appID, err := splitID(id)
	if err != nil {
		return nil, err
	}
	a, err := ca.get(ctx, c, acct, appID)
	if err != nil {
		return nil, err
	}
	return containerOut(acct, a)
}

// update patches maxInstances in place and rolls out image / instanceType changes.
func (ca containersApplication) update(ctx context.Context, c *client, tc targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	acct, appID, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p containerProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	cur, err := ca.get(ctx, c, acct, appID)
	if err != nil {
		return nil, err
	}
	base := "/accounts/" + acct + "/containers/applications/" + appID
	if p.MaxInstances > 0 && p.MaxInstances != cur.MaxInstances {
		if _, _, err := c.do(ctx, http.MethodPatch, base, nil, map[string]any{"max_instances": p.MaxInstances}); err != nil {
			return nil, err
		}
	}
	target := map[string]any{}
	if p.Image != "" && p.Image != cur.Configuration.Image {
		target["image"] = p.Image
	}
	if p.InstanceType != "" && p.InstanceType != instanceTypeOf(cur.Configuration.VCPU, cur.Configuration.MemoryMiB) {
		if _, ok := instanceTypes[p.InstanceType]; !ok {
			return nil, fmt.Errorf("unknown instanceType %q", p.InstanceType)
		}
		target["instance_type"] = p.InstanceType
	}
	if len(target) > 0 {
		body := map[string]any{
			"description":          "formae update",
			"strategy":             "rolling",
			"kind":                 "full_auto",
			"step_percentage":      100,
			"target_configuration": target,
		}
		if _, _, err := c.do(ctx, http.MethodPost, base+"/rollouts", nil, body); err != nil {
			return nil, err
		}
	}
	return ca.read(ctx, c, tc, id)
}

func (containersApplication) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	acct, appID, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/accounts/"+acct+"/containers/applications/"+appID, nil, nil)
	return err
}

func (containersApplication) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	if tc.AccountID == "" {
		return nil, fmt.Errorf("target config accountId is required to list Containers applications")
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+tc.AccountID+"/containers/applications", nil, nil)
	if err != nil {
		return nil, err
	}
	var apps []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res, &apps); err != nil {
		return nil, err
	}
	ids := []string{}
	for _, a := range apps {
		ids = append(ids, tc.AccountID+"/"+a.ID)
	}
	return ids, nil
}
