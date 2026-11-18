// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/platform-engineering-labs/formae/pkg/model"
	"github.com/platform-engineering-labs/formae/pkg/plugin"
	"github.com/platform-engineering-labs/formae/pkg/plugin/resource"
)

// ErrNotImplemented is returned for resource types this plugin does not handle.
var ErrNotImplemented = errors.New("resource type not implemented")

// Plugin implements the Formae ResourcePlugin interface.
// The SDK automatically provides identity methods (Name, Version, Namespace)
// by reading formae-plugin.pkl at startup.
type Plugin struct{}

// Compile-time check: Plugin must satisfy ResourcePlugin interface.
var _ plugin.ResourcePlugin = &Plugin{}

// =============================================================================
// Configuration Methods
// =============================================================================

// RateLimit returns the rate limiting configuration for this plugin.
// Adjust MaxRequestsPerSecondForNamespace based on your provider's API limits.
func (p *Plugin) RateLimit() model.RateLimitConfig {
	return model.RateLimitConfig{
		Scope:                            model.RateLimitScopeNamespace,
		MaxRequestsPerSecondForNamespace: 4, // API limit is 1200 req / 5 min per user
	}
}

// DiscoveryFilters returns filters to exclude certain resources from discovery.
// Resources matching ALL conditions in a filter are excluded.
// Return nil if you want to discover all resources.
func (p *Plugin) DiscoveryFilters() []model.MatchFilter {
	// Example: exclude resources with a specific tag
	// return []model.MatchFilter{
	//     {
	//         ResourceTypes: []string{"CLOUDFLARE::Service::Resource"},
	//         Conditions: []model.FilterCondition{
	//             {PropertyPath: "$.Tags[?(@.Key=='skip-discovery')].Value", PropertyValue: "true"},
	//         },
	//     },
	// }
	return nil
}

// LabelConfig returns the configuration for extracting human-readable labels
// from discovered resources.
func (p *Plugin) LabelConfig() model.LabelConfig {
	return model.LabelConfig{
		// Default JSONPath query to extract label from resources
		// Example for tagged resources: $.Tags[?(@.Key=='Name')].Value
		DefaultQuery: "$.name",

		// Override for specific resource types
		ResourceOverrides: map[string]string{
			"CLOUDFLARE::KV::Namespace": "$.title",
		},
	}
}

// =============================================================================
// Dispatch and CRUD
// =============================================================================

// targetConfig is the Cloudflare target configuration. The API token is never
// part of it: it is read from CLOUDFLARE_API_TOKEN.
type targetConfig struct {
	AccountID string `json:"accountId,omitempty"`
	ZoneID    string `json:"zoneId,omitempty"` // optional: restrict DNS discovery to one zone
	BaseURL   string `json:"baseUrl,omitempty"`
}

func asAPIError(err error, target **apiError) bool { return errors.As(err, target) }

func (p *Plugin) dispatch(resourceType string, rawTarget json.RawMessage) (provisioner, *client, targetConfig, resource.OperationErrorCode, error) {
	var tc targetConfig
	pr, ok := provisioners[resourceType]
	if !ok {
		return nil, nil, tc, resource.OperationErrorCodeInvalidRequest, fmt.Errorf("%w: %q", ErrNotImplemented, resourceType)
	}
	if len(rawTarget) > 0 {
		if err := json.Unmarshal(rawTarget, &tc); err != nil {
			return nil, nil, tc, resource.OperationErrorCodeInvalidRequest, fmt.Errorf("invalid target config: %w", err)
		}
	}
	token := os.Getenv("CLOUDFLARE_API_TOKEN")
	if token == "" {
		return nil, nil, tc, resource.OperationErrorCodeInvalidCredentials, errors.New("CLOUDFLARE_API_TOKEN must be set")
	}
	return pr, newClient(tc.BaseURL, token), tc, "", nil
}

func fail(op resource.Operation, code resource.OperationErrorCode, msg string) *resource.ProgressResult {
	return &resource.ProgressResult{Operation: op, OperationStatus: resource.OperationStatusFailure, ErrorCode: code, StatusMessage: msg}
}

func hardError(err error) error {
	if errors.Is(err, ErrNotImplemented) {
		return err
	}
	return nil
}

// Create provisions a new resource. Cloudflare's API is synchronous for every
// type implemented here, so results are always final.
func (p *Plugin) Create(ctx context.Context, req *resource.CreateRequest) (*resource.CreateResult, error) {
	pr, c, tc, code, err := p.dispatch(req.ResourceType, req.TargetConfig)
	if err != nil {
		return &resource.CreateResult{ProgressResult: fail(resource.OperationCreate, code, err.Error())}, hardError(err)
	}
	id, out, err := pr.create(ctx, c, tc, req.Properties)
	if err != nil {
		return &resource.CreateResult{ProgressResult: fail(resource.OperationCreate, errCode(err), err.Error())}, nil
	}
	return &resource.CreateResult{ProgressResult: &resource.ProgressResult{
		Operation: resource.OperationCreate, OperationStatus: resource.OperationStatusSuccess,
		NativeID: id, ResourceProperties: out,
	}}, nil
}

// Read retrieves the current state of a resource.
func (p *Plugin) Read(ctx context.Context, req *resource.ReadRequest) (*resource.ReadResult, error) {
	pr, c, tc, code, err := p.dispatch(req.ResourceType, req.TargetConfig)
	if err != nil {
		return &resource.ReadResult{ResourceType: req.ResourceType, ErrorCode: code}, hardError(err)
	}
	out, err := pr.read(ctx, c, tc, req.NativeID)
	if err != nil {
		return &resource.ReadResult{ResourceType: req.ResourceType, ErrorCode: errCode(err)}, nil
	}
	return &resource.ReadResult{ResourceType: req.ResourceType, Properties: string(out)}, nil
}

// Update modifies an existing resource using the desired properties.
func (p *Plugin) Update(ctx context.Context, req *resource.UpdateRequest) (*resource.UpdateResult, error) {
	pr, c, tc, code, err := p.dispatch(req.ResourceType, req.TargetConfig)
	if err != nil {
		return &resource.UpdateResult{ProgressResult: fail(resource.OperationUpdate, code, err.Error())}, hardError(err)
	}
	out, err := pr.update(ctx, c, tc, req.NativeID, req.DesiredProperties)
	if err != nil {
		return &resource.UpdateResult{ProgressResult: fail(resource.OperationUpdate, errCode(err), err.Error())}, nil
	}
	return &resource.UpdateResult{ProgressResult: &resource.ProgressResult{
		Operation: resource.OperationUpdate, OperationStatus: resource.OperationStatusSuccess,
		NativeID: req.NativeID, ResourceProperties: out,
	}}, nil
}

// Delete removes a resource. A resource that is already gone counts as success.
func (p *Plugin) Delete(ctx context.Context, req *resource.DeleteRequest) (*resource.DeleteResult, error) {
	pr, c, tc, code, err := p.dispatch(req.ResourceType, req.TargetConfig)
	if err != nil {
		return &resource.DeleteResult{ProgressResult: fail(resource.OperationDelete, code, err.Error())}, hardError(err)
	}
	if err := pr.delete(ctx, c, tc, req.NativeID); err != nil && !isNotFound(err) {
		return &resource.DeleteResult{ProgressResult: fail(resource.OperationDelete, errCode(err), err.Error())}, nil
	}
	return &resource.DeleteResult{ProgressResult: &resource.ProgressResult{
		Operation: resource.OperationDelete, OperationStatus: resource.OperationStatusSuccess, NativeID: req.NativeID,
	}}, nil
}

// Status is never needed: every operation completes synchronously.
func (p *Plugin) Status(ctx context.Context, req *resource.StatusRequest) (*resource.StatusResult, error) {
	return &resource.StatusResult{ProgressResult: &resource.ProgressResult{
		Operation: resource.OperationCheckStatus, OperationStatus: resource.OperationStatusSuccess,
	}}, nil
}

// List returns all native ids of a type, for discovery.
func (p *Plugin) List(ctx context.Context, req *resource.ListRequest) (*resource.ListResult, error) {
	pr, c, tc, _, err := p.dispatch(req.ResourceType, req.TargetConfig)
	if err != nil {
		if errors.Is(err, ErrNotImplemented) {
			return &resource.ListResult{NativeIDs: []string{}}, nil
		}
		return &resource.ListResult{NativeIDs: []string{}}, err
	}
	ids, err := pr.list(ctx, c, tc)
	if err != nil {
		return &resource.ListResult{NativeIDs: []string{}}, err
	}
	return &resource.ListResult{NativeIDs: ids}, nil
}
