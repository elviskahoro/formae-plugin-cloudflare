// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/platform-engineering-labs/formae/pkg/plugin/resource"
)

func TestContainersApplicationLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	var app map[string]any
	var rollout map[string]any
	var patched map[string]any
	reply := func(w http.ResponseWriter, code int, result any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	view := func() map[string]any {
		cfg := app["configuration"].(map[string]any)
		it := instanceTypes[cfg["instance_type"].(string)]
		return map[string]any{
			"id": "app1", "name": app["name"], "max_instances": app["max_instances"],
			"configuration":   map[string]any{"image": cfg["image"], "vcpu": it[0], "memory_mib": it[1]},
			"durable_objects": app["durable_objects"],
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/accounts/a1/containers/applications", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&app)
			reply(w, 200, view())
			return
		}
		if app == nil {
			reply(w, 200, []any{})
			return
		}
		reply(w, 200, []any{view()})
	})
	mux.HandleFunc("/accounts/a1/containers/applications/app1/rollouts", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&rollout)
		cfg := app["configuration"].(map[string]any)
		for k, v := range rollout["target_configuration"].(map[string]any) {
			cfg[k] = v
		}
		reply(w, 200, map[string]any{})
	})
	mux.HandleFunc("/accounts/a1/containers/applications/app1", func(w http.ResponseWriter, r *http.Request) {
		if app == nil {
			reply(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodPatch:
			_ = json.NewDecoder(r.Body).Decode(&patched)
			app["max_instances"] = patched["max_instances"]
			reply(w, 200, view())
		case http.MethodDelete:
			app = nil
			reply(w, 200, nil)
		default:
			reply(w, 200, view())
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeContainer, TargetConfig: target(srv),
		Properties: json.RawMessage(`{"name":"web","image":"registry.cloudflare.com/a1/web:v1","durableObjectNamespaceId":"ns1"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/app1" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	if app["scheduling_policy"] != "default" || app["max_instances"] != float64(1) ||
		app["durable_objects"].(map[string]any)["namespace_id"] != "ns1" {
		t.Fatalf("create body = %+v", app)
	}
	out := string(cr.ProgressResult.ResourceProperties)
	if !strings.Contains(out, `"instanceType":"standard-1"`) || !strings.Contains(out, `"durableObjectNamespaceId":"ns1"`) {
		t.Fatalf("create output = %s", out)
	}

	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeContainer, NativeID: "a1/app1", TargetConfig: target(srv),
		DesiredProperties: json.RawMessage(`{"name":"web","image":"registry.cloudflare.com/a1/web:v2","instanceType":"basic","maxInstances":2,"durableObjectNamespaceId":"ns1"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("update: %+v", up.ProgressResult)
	}
	if patched["max_instances"] != float64(2) {
		t.Fatalf("patch = %+v", patched)
	}
	tgt := rollout["target_configuration"].(map[string]any)
	if tgt["image"] != "registry.cloudflare.com/a1/web:v2" || tgt["instance_type"] != "basic" || rollout["strategy"] != "rolling" {
		t.Fatalf("rollout = %+v", rollout)
	}
	if !strings.Contains(string(up.ProgressResult.ResourceProperties), `"instanceType":"basic"`) {
		t.Fatalf("update output = %s", up.ProgressResult.ResourceProperties)
	}

	lr, _ := p.List(ctx, &resource.ListRequest{ResourceType: typeContainer, TargetConfig: target(srv)})
	if len(lr.NativeIDs) != 1 || lr.NativeIDs[0] != "a1/app1" {
		t.Fatalf("list = %+v", lr.NativeIDs)
	}
	dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeContainer, NativeID: "a1/app1", TargetConfig: target(srv)})
	if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("delete: %+v", dl.ProgressResult)
	}
	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeContainer, NativeID: "a1/app1", TargetConfig: target(srv)})
	if rd.ErrorCode != resource.OperationErrorCodeNotFound {
		t.Fatalf("read after delete: %+v", rd)
	}
}

func TestContainersApplicationValidation(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	p := &Plugin{}
	cr, _ := p.Create(context.Background(), &resource.CreateRequest{ResourceType: typeContainer, TargetConfig: target(srv),
		Properties: json.RawMessage(`{"name":"web","image":"x","instanceType":"huge","durableObjectNamespaceId":"ns1"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusFailure {
		t.Fatalf("unknown instanceType should fail: %+v", cr.ProgressResult)
	}
}
