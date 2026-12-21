// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package scanners

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azqr/internal/models"
)

func forbiddenTransport() costScannerTransport {
	return func(req *http.Request) (*http.Response, error) {
		headers := http.Header{"Content-Type": []string{"application/json"}}
		body := `{"error":{"code":"AuthorizationFailed","message":"denied"}}`
		return &http.Response{StatusCode: http.StatusForbidden, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	}
}

func TestSubscriptionDiscoveryReturnsErrorInsteadOfExiting(t *testing.T) {
	opts := az.NewDefaultClientOptions()
	opts.Transport = forbiddenTransport()

	subs, err := (&SubcriptionDiscovery{}).ListSubscriptions(context.Background(), costScannerCredential{}, nil, models.NewFilters(), opts)
	if err == nil || !strings.Contains(err.Error(), "failed to list subscriptions") {
		t.Fatalf("expected list subscriptions error, got subs=%v err=%v", subs, err)
	}
}

func TestManagementGroupDiscoveryReturnsErrorInsteadOfExiting(t *testing.T) {
	opts := az.NewDefaultClientOptions()
	opts.Transport = forbiddenTransport()

	subs, err := (ManagementGroupDiscovery{}).ListSubscriptions(context.Background(), costScannerCredential{}, []string{"mg"}, models.NewFilters(), opts)
	if err == nil || !strings.Contains(err.Error(), "failed to list management group subscriptions") {
		t.Fatalf("expected management group error, got subs=%v err=%v", subs, err)
	}
}

func TestCostScannerScanReturnsErrorInsteadOfExiting(t *testing.T) {
	opts := az.NewDefaultClientOptions()
	opts.Transport = forbiddenTransport()

	results, err := (&CostScanner{}).Scan(context.Background(), &models.ScannerConfig{
		Cred: costScannerCredential{}, ClientOptions: opts,
		SubscriptionID: "00000000-0000-0000-0000-000000000001", SubscriptionName: "test",
	})
	if err == nil || !strings.Contains(err.Error(), "failed to query costs") {
		t.Fatalf("expected cost query error, got results=%v err=%v", results, err)
	}
}
