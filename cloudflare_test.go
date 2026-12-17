// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/platform-engineering-labs/formae/pkg/plugin/resource"
)

// fakeAPI is an in-memory Cloudflare API for DNS records and KV namespaces.
func fakeAPI(t *testing.T) *httptest.Server {
	t.Helper()
	records := map[string]map[string]any{}
	namespaces := map[string]string{}
	write := func(w http.ResponseWriter, code int, result any, pages int) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result,
			"result_info": map[string]int{"total_pages": pages}, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
		_ = pages
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/zones", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, []map[string]string{{"id": "z1"}}, 1)
	})
	mux.HandleFunc("/zones/z1/dns_records", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			write(w, 401, nil, 1)
			return
		}
		if r.Method == http.MethodPost {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			id := fmt.Sprintf("r%d", len(records)+1)
			b["id"] = id
			records[id] = b
			write(w, 200, b, 1)
			return
		}
		list := []map[string]any{}
		for _, r := range records {
			list = append(list, r)
		}
		write(w, 200, list, 1)
	})
	mux.HandleFunc("/zones/z1/dns_records/", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/zones/z1/dns_records/"):]
		rec, ok := records[id]
		if !ok {
			write(w, 404, nil, 1)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			b["id"] = id
			records[id] = b
			write(w, 200, b, 1)
		case http.MethodDelete:
			delete(records, id)
			write(w, 200, map[string]string{"id": id}, 1)
		default:
			write(w, 200, rec, 1)
		}
	})
	mux.HandleFunc("/accounts/a1/storage/kv/namespaces", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			namespaces["n1"] = b["title"]
			write(w, 200, map[string]string{"id": "n1", "title": b["title"]}, 1)
			return
		}
		list := []map[string]string{}
		for id, title := range namespaces {
			list = append(list, map[string]string{"id": id, "title": title})
		}
		write(w, 200, list, 1)
	})
	mux.HandleFunc("/accounts/a1/storage/kv/namespaces/n1", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			namespaces["n1"] = b["title"]
			write(w, 200, nil, 1)
		case http.MethodDelete:
			delete(namespaces, "n1")
			write(w, 200, nil, 1)
		default:
			write(w, 200, map[string]string{"id": "n1", "title": namespaces["n1"]}, 1)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func target(srv *httptest.Server) json.RawMessage {
	b, _ := json.Marshal(targetConfig{AccountID: "a1", BaseURL: srv.URL})
	return b
}

func TestDNSRecordLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	srv := fakeAPI(t)
	p := &Plugin{}
	ctx := context.Background()

	cr, err := p.Create(ctx, &resource.CreateRequest{ResourceType: typeDNSRecord, TargetConfig: target(srv),
		Properties: json.RawMessage(`{"zoneId":"z1","name":"a.example.com","recordType":"A","content":"192.0.2.1","proxied":true}`)})
	if err != nil || cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("create: %v %+v", err, cr.ProgressResult)
	}
	id := cr.ProgressResult.NativeID
	if id != "z1/r1" {
		t.Fatalf("native id = %q", id)
	}

	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeDNSRecord, NativeID: id, TargetConfig: target(srv)})
	var props dnsProps
	if err := json.Unmarshal([]byte(rd.Properties), &props); err != nil || props.Content != "192.0.2.1" || props.ZoneID != "z1" || props.TTL != 1 {
		t.Fatalf("read: %v %+v (%s)", err, props, rd.Properties)
	}

	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeDNSRecord, NativeID: id, TargetConfig: target(srv),
		DesiredProperties: json.RawMessage(`{"zoneId":"z1","name":"a.example.com","recordType":"A","content":"192.0.2.2","ttl":300}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("update: %+v", up.ProgressResult)
	}

	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeDNSRecord, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 1 || ls.NativeIDs[0] != id {
		t.Fatalf("list: %v %+v", err, ls)
	}

	for i := 0; i < 2; i++ { // second delete must be idempotent
		dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeDNSRecord, NativeID: id, TargetConfig: target(srv)})
		if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
			t.Fatalf("delete #%d: %+v", i, dl.ProgressResult)
		}
	}
	rd, _ = p.Read(ctx, &resource.ReadRequest{ResourceType: typeDNSRecord, NativeID: id, TargetConfig: target(srv)})
	if rd.ErrorCode != resource.OperationErrorCodeNotFound {
		t.Fatalf("read after delete: %+v", rd)
	}
}

func TestKVNamespaceLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	srv := fakeAPI(t)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeKVNS, TargetConfig: target(srv), Properties: json.RawMessage(`{"title":"cache"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/n1" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeKVNS, NativeID: "a1/n1", TargetConfig: target(srv), DesiredProperties: json.RawMessage(`{"title":"cache2"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("update: %+v", up.ProgressResult)
	}
	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeKVNS, NativeID: "a1/n1", TargetConfig: target(srv)})
	if rd.Properties != `{"accountId":"a1","title":"cache2"}` {
		t.Fatalf("read: %s", rd.Properties)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeKVNS, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 1 {
		t.Fatalf("list: %v %+v", err, ls)
	}
}

func TestMissingToken(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	p := &Plugin{}
	cr, _ := p.Create(context.Background(), &resource.CreateRequest{ResourceType: typeKVNS, Properties: json.RawMessage(`{"title":"x"}`)})
	if cr.ProgressResult.ErrorCode != resource.OperationErrorCodeInvalidCredentials {
		t.Fatalf("got %+v", cr.ProgressResult)
	}
}

func TestBadCredentialsMapped(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "wrong")
	srv := fakeAPI(t)
	p := &Plugin{}
	cr, _ := p.Create(context.Background(), &resource.CreateRequest{ResourceType: typeDNSRecord, TargetConfig: target(srv),
		Properties: json.RawMessage(`{"zoneId":"z1","name":"a","recordType":"A","content":"1.1.1.1"}`)})
	if cr.ProgressResult.ErrorCode != resource.OperationErrorCodeInvalidCredentials {
		t.Fatalf("got %+v", cr.ProgressResult)
	}
}

func TestUnknownTypeListIsEmpty(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	ls, err := (&Plugin{}).List(context.Background(), &resource.ListRequest{ResourceType: "AWS::S3::Bucket"})
	if err != nil || len(ls.NativeIDs) != 0 {
		t.Fatalf("got %v %+v", err, ls)
	}
}

func TestRetryOn429AndRetryAfter(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			if calls == 1 {
				w.Header().Set("Retry-After", "0")
			}
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"ok":true}}`))
	}))
	defer srv.Close()
	c := newClient(srv.URL, "tok")
	c.backoff = time.Millisecond
	res, _, err := c.do(context.Background(), http.MethodPost, "/x", nil, map[string]string{"a": "b"})
	if err != nil || string(res) != `{"ok":true}` || calls != 3 {
		t.Fatalf("res=%s err=%v calls=%d", res, err, calls)
	}
}

func TestRetryGivesUp(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	c := newClient(srv.URL, "tok")
	c.backoff = time.Millisecond
	_, _, err := c.do(context.Background(), http.MethodGet, "/x", nil, nil)
	var ae *apiError
	if !errors.As(err, &ae) || ae.Status != 502 || calls != maxAttempts {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestNoRetryOn4xx(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	c := newClient(srv.URL, "tok")
	if _, _, err := c.do(context.Background(), http.MethodGet, "/x", nil, nil); err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func zoneServer(t *testing.T) *httptest.Server {
	t.Helper()
	zones := map[string]map[string]any{}
	reply := func(w http.ResponseWriter, code int, result any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result,
			"result_info": map[string]int{"total_pages": 1}, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/zones", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			b["id"], b["paused"] = "z9", false
			zones["z9"] = b
			reply(w, 200, b)
			return
		}
		list := []map[string]any{}
		for _, z := range zones {
			list = append(list, z)
		}
		reply(w, 200, list)
	})
	mux.HandleFunc("/zones/z9", func(w http.ResponseWriter, r *http.Request) {
		z, ok := zones["z9"]
		if !ok {
			reply(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodPatch:
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			z["paused"] = b["paused"]
			reply(w, 200, z)
		case http.MethodDelete:
			delete(zones, "z9")
			reply(w, 200, map[string]string{"id": "z9"})
		default:
			reply(w, 200, z)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestZoneLifecycleAndDeleteGuard(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	srv := zoneServer(t)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeZone, TargetConfig: target(srv), Properties: json.RawMessage(`{"name":"example.com","paused":true}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/z9" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	id := cr.ProgressResult.NativeID
	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeZone, NativeID: id, TargetConfig: target(srv)})
	var props zoneProps
	if err := json.Unmarshal([]byte(rd.Properties), &props); err != nil || props.Name != "example.com" || !props.Paused || props.ZoneType != "full" {
		t.Fatalf("read: %v %s", err, rd.Properties)
	}
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeZone, NativeID: id, TargetConfig: target(srv), DesiredProperties: json.RawMessage(`{"name":"example.com","paused":false}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess || !json.Valid(up.ProgressResult.ResourceProperties) {
		t.Fatalf("update: %+v", up.ProgressResult)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeZone, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 1 || ls.NativeIDs[0] != id {
		t.Fatalf("list: %v %+v", err, ls)
	}

	// Delete is refused unless explicitly enabled.
	dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeZone, NativeID: id, TargetConfig: target(srv)})
	if dl.ProgressResult.OperationStatus != resource.OperationStatusFailure {
		t.Fatalf("guarded delete should fail: %+v", dl.ProgressResult)
	}
	if rd, _ = p.Read(ctx, &resource.ReadRequest{ResourceType: typeZone, NativeID: id, TargetConfig: target(srv)}); rd.ErrorCode != "" {
		t.Fatalf("zone must survive guarded delete: %+v", rd)
	}
	t.Setenv(allowZoneDeleteEnv, "true")
	dl, _ = p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeZone, NativeID: id, TargetConfig: target(srv)})
	if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("delete: %+v", dl.ProgressResult)
	}
}

func TestWorkersScriptLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	scripts := map[string]string{}
	var gotMeta string
	reply := func(w http.ResponseWriter, code int, result any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/accounts/a1/workers/scripts", func(w http.ResponseWriter, r *http.Request) {
		list := []map[string]string{}
		for n := range scripts {
			list = append(list, map[string]string{"id": n})
		}
		reply(w, 200, list)
	})
	mux.HandleFunc("/accounts/a1/workers/scripts/", func(w http.ResponseWriter, r *http.Request) {
		rest := r.URL.Path[len("/accounts/a1/workers/scripts/"):]
		name, sub := rest, ""
		if i := strings.Index(rest, "/"); i >= 0 {
			name, sub = rest[:i], rest[i+1:]
		}
		if sub == "subdomain" && r.Method == http.MethodPost {
			reply(w, 200, map[string]bool{"enabled": true})
			return
		}
		if r.Method == http.MethodPut {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				reply(w, 400, nil)
				return
			}
			gotMeta = r.FormValue("metadata")
			f, _, err := r.FormFile("worker.js")
			if err != nil {
				reply(w, 400, nil)
				return
			}
			b, _ := io.ReadAll(f)
			scripts[name] = string(b)
			reply(w, 200, map[string]string{"id": name})
			return
		}
		src, ok := scripts[name]
		if !ok {
			reply(w, 404, nil)
			return
		}
		switch {
		case r.Method == http.MethodDelete:
			delete(scripts, name)
			reply(w, 200, nil)
		case sub == "content/v2":
			_, _ = w.Write([]byte(src))
		case sub == "subdomain":
			reply(w, 200, map[string]bool{"enabled": true})
		case sub == "settings":
			reply(w, 200, map[string]string{"compatibility_date": "2025-01-01"})
		default:
			reply(w, 404, nil)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeWorker, TargetConfig: target(srv), Properties: json.RawMessage(`{"name":"hello","content":"export default {}"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/hello" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	if !strings.Contains(gotMeta, `"main_module":"worker.js"`) || !strings.Contains(gotMeta, "2025-01-01") {
		t.Fatalf("metadata = %s", gotMeta)
	}
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeWorker, NativeID: "a1/hello", TargetConfig: target(srv), DesiredProperties: json.RawMessage(`{"name":"hello","content":"v2"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
		t.Fatalf("update: %+v", up.ProgressResult)
	}
	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeWorker, NativeID: "a1/hello", TargetConfig: target(srv)})
	var props workerProps
	if err := json.Unmarshal([]byte(rd.Properties), &props); err != nil || props.Content != "v2" || props.CompatibilityDate != "2025-01-01" {
		t.Fatalf("read: %v %s", err, rd.Properties)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeWorker, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 1 || ls.NativeIDs[0] != "a1/hello" {
		t.Fatalf("list: %v %+v", err, ls)
	}
	for i := 0; i < 2; i++ {
		dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeWorker, NativeID: "a1/hello", TargetConfig: target(srv)})
		if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
			t.Fatalf("delete #%d: %+v", i, dl.ProgressResult)
		}
	}
}

func TestModuleSource(t *testing.T) {
	multi := "--b\r\nContent-Disposition: form-data; name=\"worker.js\"\r\nContent-Type: application/javascript+module\r\n\r\nexport default {};\r\n--b--\r\n"
	if got, err := moduleSource(multi, "multipart/form-data; boundary=b"); err != nil || got != "export default {};" {
		t.Fatalf("multipart: %q %v", got, err)
	}
	if got, _ := moduleSource("raw", "application/javascript"); got != "raw" {
		t.Fatalf("raw: %q", got)
	}
}

func TestR2BucketLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	class := map[string]string{}
	var patchHeader string
	reply := func(w http.ResponseWriter, code int, result any, cursor string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result,
			"result_info": map[string]string{"cursor": cursor}, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/accounts/a1/r2/buckets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			sc := "Standard"
			if b["storageClass"] != "" {
				sc = b["storageClass"]
			}
			class[b["name"]] = sc
			reply(w, 200, map[string]string{"name": b["name"], "storage_class": sc}, "")
			return
		}
		// two pages: the second is requested with the cursor
		if r.URL.Query().Get("cursor") == "" {
			reply(w, 200, map[string]any{"buckets": []map[string]string{{"name": "one"}}}, "next")
			return
		}
		reply(w, 200, map[string]any{"buckets": []map[string]string{{"name": "two"}}}, "")
	})
	mux.HandleFunc("/accounts/a1/r2/buckets/", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path[len("/accounts/a1/r2/buckets/"):]
		sc, ok := class[name]
		if !ok {
			reply(w, 404, nil, "")
			return
		}
		switch r.Method {
		case http.MethodPatch:
			patchHeader = r.Header.Get("cf-r2-storage-class")
			class[name] = patchHeader
			reply(w, 200, map[string]string{"name": name, "storage_class": patchHeader}, "")
		case http.MethodDelete:
			delete(class, name)
			reply(w, 200, map[string]string{}, "")
		default:
			reply(w, 200, map[string]string{"name": name, "storage_class": sc}, "")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeR2, TargetConfig: target(srv), Properties: json.RawMessage(`{"name":"assets"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/assets" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	// Infrequent Access is billed on real Cloudflare, so only the fake API covers it.
	ia, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeR2, TargetConfig: target(srv), Properties: json.RawMessage(`{"name":"cold","storageClass":"InfrequentAccess"}`)})
	if ia.ProgressResult.OperationStatus != resource.OperationStatusSuccess || class["cold"] != "InfrequentAccess" {
		t.Fatalf("create IA: %+v class=%q", ia.ProgressResult, class["cold"])
	}
	_, _ = p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeR2, NativeID: "a1/cold", TargetConfig: target(srv)})
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeR2, NativeID: "a1/assets", TargetConfig: target(srv), DesiredProperties: json.RawMessage(`{"name":"assets","storageClass":"InfrequentAccess"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess || patchHeader != "InfrequentAccess" {
		t.Fatalf("update: %+v header=%q", up.ProgressResult, patchHeader)
	}
	rd, _ := p.Read(ctx, &resource.ReadRequest{ResourceType: typeR2, NativeID: "a1/assets", TargetConfig: target(srv)})
	if rd.Properties != `{"accountId":"a1","name":"assets","storageClass":"InfrequentAccess"}` {
		t.Fatalf("read: %s", rd.Properties)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeR2, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 2 || ls.NativeIDs[1] != "a1/two" {
		t.Fatalf("list (cursor pagination): %v %+v", err, ls)
	}
	for i := 0; i < 2; i++ {
		dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeR2, NativeID: "a1/assets", TargetConfig: target(srv)})
		if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
			t.Fatalf("delete #%d: %+v", i, dl.ProgressResult)
		}
	}
}

func TestD1DatabaseLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	dbs := map[string]map[string]any{}
	reply := func(w http.ResponseWriter, code int, result any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result,
			"result_info": map[string]int{"total_pages": 1}, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/accounts/a1/d1/database", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			d := map[string]any{"uuid": "u1", "name": b["name"], "read_replication": map[string]string{"mode": "disabled"}}
			dbs["u1"] = d
			reply(w, 200, d)
			return
		}
		list := []map[string]any{}
		for _, d := range dbs {
			list = append(list, d)
		}
		reply(w, 200, list)
	})
	mux.HandleFunc("/accounts/a1/d1/database/u1", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dbs["u1"]
		if !ok {
			reply(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodPatch:
			var b struct {
				RR map[string]string `json:"read_replication"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			d["read_replication"] = b.RR
			reply(w, 200, d)
		case http.MethodDelete:
			delete(dbs, "u1")
			reply(w, 200, nil)
		default:
			reply(w, 200, d)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := &Plugin{}
	ctx := context.Background()

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeD1, TargetConfig: target(srv), Properties: json.RawMessage(`{"name":"app","readReplication":"auto"}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "a1/u1" ||
		string(cr.ProgressResult.ResourceProperties) != `{"accountId":"a1","name":"app","readReplication":"auto"}` {
		t.Fatalf("create: %+v %s", cr.ProgressResult, cr.ProgressResult.ResourceProperties)
	}
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeD1, NativeID: "a1/u1", TargetConfig: target(srv), DesiredProperties: json.RawMessage(`{"name":"app","readReplication":"disabled"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess || string(up.ProgressResult.ResourceProperties) != `{"accountId":"a1","name":"app","readReplication":"disabled"}` {
		t.Fatalf("update: %+v", up.ProgressResult)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeD1, TargetConfig: target(srv)})
	if err != nil || len(ls.NativeIDs) != 1 || ls.NativeIDs[0] != "a1/u1" {
		t.Fatalf("list: %v %+v", err, ls)
	}
	for i := 0; i < 2; i++ {
		dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeD1, NativeID: "a1/u1", TargetConfig: target(srv)})
		if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
			t.Fatalf("delete #%d: %+v", i, dl.ProgressResult)
		}
	}
}

func TestWAFCustomRulesetLifecycle(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok")
	sets := map[string]map[string]any{}
	reply := func(w http.ResponseWriter, code int, result any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": code < 300, "result": result,
			"result_info": map[string]int{"total_pages": 1}, "errors": []map[string]any{{"code": 1, "message": "boom"}}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/zones/z1/rulesets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["phase"] != "http_request_firewall_custom" || b["kind"] != "zone" {
				reply(w, 400, nil)
				return
			}
			b["id"] = "rs1"
			sets["rs1"] = b
			reply(w, 200, b)
			return
		}
		list := []map[string]any{{"id": "managed", "kind": "managed", "phase": "http_request_sanitize"}}
		for _, s := range sets {
			list = append(list, s)
		}
		reply(w, 200, list)
	})
	mux.HandleFunc("/zones/z1/rulesets/rs1", func(w http.ResponseWriter, r *http.Request) {
		s, ok := sets["rs1"]
		if !ok {
			reply(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			s["name"], s["rules"] = b["name"], b["rules"]
			reply(w, 200, s)
		case http.MethodDelete:
			delete(sets, "rs1")
			reply(w, 200, nil)
		default:
			reply(w, 200, s)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := &Plugin{}
	ctx := context.Background()
	tgt, _ := json.Marshal(targetConfig{AccountID: "a1", ZoneID: "z1", BaseURL: srv.URL})

	cr, _ := p.Create(ctx, &resource.CreateRequest{ResourceType: typeWAF, TargetConfig: tgt,
		Properties: json.RawMessage(`{"zoneId":"z1","name":"edge","rules":[{"description":"d","expression":"(ip.src eq 192.0.2.1)","action":"block","enabled":true}]}`)})
	if cr.ProgressResult.OperationStatus != resource.OperationStatusSuccess || cr.ProgressResult.NativeID != "z1/rs1" {
		t.Fatalf("create: %+v", cr.ProgressResult)
	}
	up, _ := p.Update(ctx, &resource.UpdateRequest{ResourceType: typeWAF, NativeID: "z1/rs1", TargetConfig: tgt, DesiredProperties: json.RawMessage(`{"zoneId":"z1","name":"edge"}`)})
	if up.ProgressResult.OperationStatus != resource.OperationStatusSuccess || string(up.ProgressResult.ResourceProperties) != `{"zoneId":"z1","name":"edge","rules":[]}` {
		t.Fatalf("update to no rules: %+v %s", up.ProgressResult, up.ProgressResult.ResourceProperties)
	}
	ls, err := p.List(ctx, &resource.ListRequest{ResourceType: typeWAF, TargetConfig: tgt})
	if err != nil || len(ls.NativeIDs) != 1 || ls.NativeIDs[0] != "z1/rs1" {
		t.Fatalf("list should only return the custom ruleset: %v %+v", err, ls)
	}
	for i := 0; i < 2; i++ {
		dl, _ := p.Delete(ctx, &resource.DeleteRequest{ResourceType: typeWAF, NativeID: "z1/rs1", TargetConfig: tgt})
		if dl.ProgressResult.OperationStatus != resource.OperationStatusSuccess {
			t.Fatalf("delete #%d: %+v", i, dl.ProgressResult)
		}
	}
}
