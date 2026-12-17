// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/platform-engineering-labs/formae/pkg/plugin/resource"
)

const (
	typeDNSRecord = "NET::DNS::Record"
	typeKVNS      = "NET::KV::Namespace"
	typeZone      = "NET::DNS::Zone"
	typeWorker    = "NET::Workers::Script"
	typeR2        = "NET::R2::Bucket"
	typeD1        = "NET::D1::Database"
	typeWAF       = "NET::WAF::CustomRuleset"
	typeContainer = "NET::Containers::Application"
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
	typeWorker:    workersScript{},
	typeR2:        r2Bucket{},
	typeD1:        d1Database{},
	typeWAF:       wafRuleset{},
	typeContainer: containersApplication{},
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
