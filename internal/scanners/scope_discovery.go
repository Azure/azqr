// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package scanners

import (
	"context"
	"fmt"
	"sort"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/managementgroups/armmanagementgroups"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

// ScopeItem is the ID and display name of a subscription or management group.
type ScopeItem struct {
	ID   string
	Name string
}

// ListAccessibleSubscriptions returns the enabled subscriptions the credential can see, sorted
// by name. Unlike the scan discovery it reports failures as errors instead of exiting.
func ListAccessibleSubscriptions(ctx context.Context, cred azcore.TokenCredential, options *arm.ClientOptions) ([]ScopeItem, error) {
	client, err := armsubscription.NewSubscriptionsClient(cred, options)
	if err != nil {
		return nil, fmt.Errorf("failed to create subscriptions client: %w", err)
	}

	items := []ScopeItem{}
	pager := client.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list subscriptions: %w", err)
		}
		for _, s := range page.Value {
			if s.SubscriptionID == nil {
				continue
			}
			if s.State != nil && (*s.State == armsubscription.SubscriptionStateDisabled || *s.State == armsubscription.SubscriptionStateDeleted) {
				continue
			}
			item := ScopeItem{ID: *s.SubscriptionID, Name: *s.SubscriptionID}
			if s.DisplayName != nil {
				item.Name = *s.DisplayName
			}
			items = append(items, item)
		}
	}
	sortScopeItems(items)
	return items, nil
}

// ListAccessibleManagementGroups returns the management groups the credential can see, sorted
// by name.
func ListAccessibleManagementGroups(ctx context.Context, cred azcore.TokenCredential, options *arm.ClientOptions) ([]ScopeItem, error) {
	client, err := armmanagementgroups.NewClient(cred, options)
	if err != nil {
		return nil, fmt.Errorf("failed to create management groups client: %w", err)
	}

	items := []ScopeItem{}
	pager := client.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list management groups: %w", err)
		}
		for _, g := range page.Value {
			if g.Name == nil {
				continue
			}
			item := ScopeItem{ID: *g.Name, Name: *g.Name}
			if g.Properties != nil && g.Properties.DisplayName != nil {
				item.Name = *g.Properties.DisplayName
			}
			items = append(items, item)
		}
	}
	sortScopeItems(items)
	return items, nil
}

func sortScopeItems(items []ScopeItem) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
}
