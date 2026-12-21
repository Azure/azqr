// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"sync"
	"time"

	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azqr/internal/scanners"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// preflightTimeout bounds the credential check that precedes a scan.
const preflightTimeout = 20 * time.Second

// credentialHint prefixes credential failures so the UI can tell users what to do.
const credentialHint = "Azure credentials are not available or have expired; sign in (for example with 'az login') and try again" //nolint:gosec // G101: user-facing hint text, not a credential

// ScopeItem is a subscription or management group the credential can see: names and IDs only.
type ScopeItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ScopeList is what the scan form offers. Management group discovery often needs extra
// permissions, so its failure is reported in ManagementGroupsError without failing the list.
type ScopeList struct {
	Subscriptions         []ScopeItem `json:"subscriptions"`
	ManagementGroups      []ScopeItem `json:"managementGroups"`
	ManagementGroupsError string      `json:"managementGroupsError,omitempty"`
}

// ScopeSource lists the scopes visible to the current Azure credential.
type ScopeSource interface {
	Subscriptions(ctx context.Context) ([]scanners.ScopeItem, error)
	ManagementGroups(ctx context.Context) ([]scanners.ScopeItem, error)
}

type azureScopes struct{}

func (azureScopes) Subscriptions(ctx context.Context) ([]scanners.ScopeItem, error) {
	cred, err := az.NewAzureCredentialE()
	if err != nil {
		return nil, err
	}
	return scanners.ListAccessibleSubscriptions(ctx, cred, az.NewDefaultClientOptions())
}

func (azureScopes) ManagementGroups(ctx context.Context) ([]scanners.ScopeItem, error) {
	cred, err := az.NewAzureCredentialE()
	if err != nil {
		return nil, err
	}
	return scanners.ListAccessibleManagementGroups(ctx, cred, az.NewDefaultClientOptions())
}

// checkCredentials fails when the process has no usable Azure credential.
func checkCredentials(ctx context.Context) error {
	cred, err := az.NewAzureCredentialE()
	if err != nil {
		return err
	}
	scope := az.GetResourceManagerEndpoint() + "/.default"
	_, err = cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{scope}})
	return err
}

// scopeDiscovery lists scopes with masking and remembers the masked-to-real subscription IDs
// it handed out, so a scan started from a masked pick uses the real ID.
type scopeDiscovery struct {
	mask masker
	src  ScopeSource

	mu    sync.Mutex
	known map[string]string // masked ID -> real ID
}

func newScopeDiscovery(mask masker, src ScopeSource) *scopeDiscovery {
	if src == nil {
		src = azureScopes{}
	}
	return &scopeDiscovery{mask: mask, src: src, known: map[string]string{}}
}

func (m *jobManager) ListScopes(ctx context.Context) (*ScopeList, error) {
	return m.disc.list(ctx)
}

func (d *scopeDiscovery) list(ctx context.Context) (*ScopeList, error) {
	subs, err := d.src.Subscriptions(ctx)
	if err != nil {
		return nil, newError(ErrUnavailable, "%s: %v", credentialHint, err)
	}

	out := &ScopeList{Subscriptions: make([]ScopeItem, 0, len(subs)), ManagementGroups: []ScopeItem{}}
	known := make(map[string]string, len(subs))
	for _, s := range subs {
		masked := d.mask.subscription(s.ID)
		known[masked] = s.ID
		out.Subscriptions = append(out.Subscriptions, ScopeItem{ID: masked, Name: s.Name})
	}
	d.mu.Lock()
	d.known = known
	d.mu.Unlock()

	groups, err := d.src.ManagementGroups(ctx)
	if err != nil {
		out.ManagementGroupsError = err.Error()
		return out, nil
	}
	for _, g := range groups {
		out.ManagementGroups = append(out.ManagementGroups, ScopeItem{ID: g.ID, Name: g.Name})
	}
	return out, nil
}

// resolveSubscriptions maps masked IDs picked from a scope list back to real IDs. A masked ID
// that was not handed out is rejected, since it would silently scan nothing.
func (d *scopeDiscovery) resolveSubscriptions(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return ids, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if unmasked, ok := d.known[id]; ok {
			out = append(out, unmasked)
			continue
		}
		if isMaskedResourceID(resourceIDPrefix + id) {
			return nil, newError(ErrInvalidArgument, "unknown masked subscription %q; refresh the scope list", id)
		}
		out = append(out, id)
	}
	return out, nil
}
