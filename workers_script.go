// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
)

// ---------------------------------------------------------------------------
// NET::Workers::Script   native id: {accountId}/{scriptName}
// ---------------------------------------------------------------------------

const workerMainModule = "worker.js"

type workersScript struct{}

type workerProps struct {
	AccountID         string `json:"accountId,omitempty"`
	Name              string `json:"name"`
	Content           string `json:"content"`
	CompatibilityDate string `json:"compatibilityDate,omitempty"`
	// DurableObjects binds Durable Object classes exported by the script.
	DurableObjects []doBinding `json:"durableObjects,omitempty"`
	// WorkersDev toggles the script's workers.dev route. Defaults to enabled when unset.
	WorkersDev *bool `json:"workersDev,omitempty"`
	// ContainerClasses marks Durable Object classes as container-backed (required by Containers applications).
	ContainerClasses []string `json:"containerClasses,omitempty"`
	// MigrationTag and NewSqliteClasses create SQLite-backed DO classes on first upload.
	MigrationTag     string   `json:"migrationTag,omitempty"`
	NewSqliteClasses []string `json:"newSqliteClasses,omitempty"`
	// DurableObjectNamespaceID (output only) is the namespace id of the first Durable Object binding.
	DurableObjectNamespaceID string `json:"durableObjectNamespaceId,omitempty"`
}

type doBinding struct {
	Name      string `json:"name"`
	ClassName string `json:"className"`
}

// upload PUTs the script as an ES module (multipart: metadata + worker.js).
func (workersScript) upload(ctx context.Context, c *client, acct string, p workerProps) error {
	meta := map[string]any{"main_module": workerMainModule}
	if p.CompatibilityDate == "" {
		p.CompatibilityDate = "2025-01-01"
	}
	meta["compatibility_date"] = p.CompatibilityDate
	if len(p.DurableObjects) > 0 {
		bs := []map[string]string{}
		for _, b := range p.DurableObjects {
			bs = append(bs, map[string]string{"type": "durable_object_namespace", "name": b.Name, "class_name": b.ClassName})
		}
		meta["bindings"] = bs
	}
	if len(p.ContainerClasses) > 0 {
		cs := []map[string]string{}
		for _, cn := range p.ContainerClasses {
			cs = append(cs, map[string]string{"class_name": cn})
		}
		meta["containers"] = cs
	}
	if len(p.NewSqliteClasses) > 0 {
		tag := p.MigrationTag
		if tag == "" {
			tag = "v1"
		}
		meta["migrations"] = map[string]any{
			"new_tag": tag,
			"steps":   []map[string]any{{"new_sqlite_classes": p.NewSqliteClasses}},
		}
	}
	mb, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="metadata"`)
	h.Set("Content-Type", "application/json")
	w, _ := mw.CreatePart(h)
	_, _ = w.Write(mb)
	h = textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, workerMainModule, workerMainModule))
	h.Set("Content-Type", "application/javascript+module")
	w, _ = mw.CreatePart(h)
	_, _ = w.Write([]byte(p.Content))
	if err := mw.Close(); err != nil {
		return err
	}
	_, _, err = c.doBody(ctx, http.MethodPut, "/accounts/"+acct+"/workers/scripts/"+p.Name, nil, buf.Bytes(), mw.FormDataContentType(), nil)
	return err
}

// setWorkersDev enables (default) or disables the script's workers.dev route.
func (workersScript) setWorkersDev(ctx context.Context, c *client, acct, name string, want *bool) error {
	enabled := want == nil || *want
	_, _, err := c.do(ctx, http.MethodPost, "/accounts/"+acct+"/workers/scripts/"+name+"/subdomain", nil,
		map[string]any{"enabled": enabled, "previews_enabled": false})
	return err
}

func (ws workersScript) create(ctx context.Context, c *client, tc targetConfig, props json.RawMessage) (string, json.RawMessage, error) {
	var p workerProps
	if err := json.Unmarshal(props, &p); err != nil {
		return "", nil, err
	}
	if p.AccountID == "" {
		p.AccountID = tc.AccountID
	}
	if p.AccountID == "" {
		return "", nil, fmt.Errorf("accountId is required (resource property or target config)")
	}
	if p.Name == "" {
		return "", nil, fmt.Errorf("name is required")
	}
	if err := ws.upload(ctx, c, p.AccountID, p); err != nil {
		return "", nil, err
	}
	if err := ws.setWorkersDev(ctx, c, p.AccountID, p.Name, p.WorkersDev); err != nil {
		return "", nil, err
	}
	id := p.AccountID + "/" + p.Name
	out, err := ws.read(ctx, c, tc, id)
	return id, out, err
}

func (workersScript) read(ctx context.Context, c *client, _ targetConfig, id string) (json.RawMessage, error) {
	acct, name, err := splitID(id)
	if err != nil {
		return nil, err
	}
	body, ctype, err := c.getText(ctx, "/accounts/"+acct+"/workers/scripts/"+name+"/content/v2")
	if err != nil {
		return nil, err
	}
	content, err := moduleSource(body, ctype)
	if err != nil {
		return nil, err
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/workers/scripts/"+name+"/settings", nil, nil)
	if err != nil {
		return nil, err
	}
	var st struct {
		CompatibilityDate string `json:"compatibility_date"`
		Bindings          []struct {
			Type        string `json:"type"`
			Name        string `json:"name"`
			ClassName   string `json:"class_name"`
			NamespaceID string `json:"namespace_id"`
		} `json:"bindings"`
	}
	if err := json.Unmarshal(res, &st); err != nil {
		return nil, err
	}
	out := workerProps{AccountID: acct, Name: name, Content: content, CompatibilityDate: st.CompatibilityDate}
	if sub, _, err := c.do(ctx, http.MethodGet, "/accounts/"+acct+"/workers/scripts/"+name+"/subdomain", nil, nil); err == nil {
		var sd struct {
			Enabled bool `json:"enabled"`
		}
		if json.Unmarshal(sub, &sd) == nil {
			out.WorkersDev = &sd.Enabled
		}
	}
	for _, b := range st.Bindings {
		if b.Type != "durable_object_namespace" {
			continue
		}
		out.DurableObjects = append(out.DurableObjects, doBinding{Name: b.Name, ClassName: b.ClassName})
		if out.DurableObjectNamespaceID == "" {
			out.DurableObjectNamespaceID = b.NamespaceID
		}
	}
	return json.Marshal(out)
}

func (ws workersScript) update(ctx context.Context, c *client, tc targetConfig, id string, desired json.RawMessage) (json.RawMessage, error) {
	acct, name, err := splitID(id)
	if err != nil {
		return nil, err
	}
	var p workerProps
	if err := json.Unmarshal(desired, &p); err != nil {
		return nil, err
	}
	p.Name = name
	if err := ws.upload(ctx, c, acct, p); err != nil {
		return nil, err
	}
	if err := ws.setWorkersDev(ctx, c, acct, name, p.WorkersDev); err != nil {
		return nil, err
	}
	return ws.read(ctx, c, tc, id)
}

func (workersScript) delete(ctx context.Context, c *client, _ targetConfig, id string) error {
	acct, name, err := splitID(id)
	if err != nil {
		return err
	}
	_, _, err = c.do(ctx, http.MethodDelete, "/accounts/"+acct+"/workers/scripts/"+name, nil, nil)
	return err
}

func (workersScript) list(ctx context.Context, c *client, tc targetConfig) ([]string, error) {
	if tc.AccountID == "" {
		return nil, fmt.Errorf("target config accountId is required to list Workers scripts")
	}
	res, _, err := c.do(ctx, http.MethodGet, "/accounts/"+tc.AccountID+"/workers/scripts", nil, nil)
	if err != nil {
		return nil, err
	}
	var scripts []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res, &scripts); err != nil {
		return nil, err
	}
	ids := []string{}
	for _, s := range scripts {
		ids = append(ids, tc.AccountID+"/"+s.ID)
	}
	return ids, nil
}

// moduleSource extracts the main module from a content/v2 response, which is
// multipart for module workers and the raw script otherwise.
func moduleSource(body, contentType string) (string, error) {
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mt, "multipart/") {
		return body, nil
	}
	mr := multipart.NewReader(strings.NewReader(body), params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		return "", fmt.Errorf("worker content has no parts: %w", err)
	}
	b, err := io.ReadAll(part)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
