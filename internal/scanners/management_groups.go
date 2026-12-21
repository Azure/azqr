package scanners

import (
	"context"
	"fmt"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/managementgroups/armmanagementgroups"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
	"github.com/rs/zerolog/log"
)

// ManagementGroupDiscovery lists the subscriptions under management groups.
type ManagementGroupDiscovery struct{}

// ListSubscriptions returns the subscriptions, keyed by ID, under the given management groups that pass the filters.
func (sc ManagementGroupDiscovery) ListSubscriptions(ctx context.Context, cred azcore.TokenCredential, groups []string, filters *models.Filters, options *arm.ClientOptions) (map[string]string, error) {
	client, err := armmanagementgroups.NewClientFactory(cred, options)
	if err != nil {
		return nil, fmt.Errorf("failed to create management groups client: %w", err)
	}
	result := map[string]string{}

	for _, group := range groups {
		subscriptions, err := listGroupSubscriptions(ctx, client, group)
		if err != nil {
			return nil, err
		}

		for _, s := range subscriptions {
			sid := *s.Name
			if filters.Azqr.IsSubscriptionExcluded(sid) {
				log.Info().Msgf("Skipping subscriptions/...%s", models.MaskSubscriptionID(sid))
				continue
			}
			result[sid] = *s.Properties.DisplayName
		}

		descendants, err := listChildManagementGroups(ctx, client, group)
		if err != nil {
			return nil, err
		}
		if len(descendants) > 0 {
			subscriptions, err := sc.ListSubscriptions(ctx, cred, descendants, filters, options)
			if err != nil {
				return nil, err
			}
			for k, v := range subscriptions {
				result[k] = v
			}
		}
	}

	return result, nil
}

func listGroupSubscriptions(ctx context.Context, client *armmanagementgroups.ClientFactory, group string) ([]*armmanagementgroups.SubscriptionUnderManagementGroup, error) {
	resultPager := client.NewManagementGroupSubscriptionsClient().NewGetSubscriptionsUnderManagementGroupPager(group, nil)

	subscriptions := make([]*armmanagementgroups.SubscriptionUnderManagementGroup, 0, 10)
	for resultPager.More() {
		pageResp, err := resultPager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list management group subscriptions: %w", err)
		}

		for _, s := range pageResp.Value {
			if s.Properties.State != to.Ptr(string(armsubscription.SubscriptionStateDisabled)) &&
				s.Properties.State != to.Ptr(string(armsubscription.SubscriptionStateDeleted)) {
				subscriptions = append(subscriptions, s)
			}
		}
	}
	return subscriptions, nil
}

func listChildManagementGroups(ctx context.Context, client *armmanagementgroups.ClientFactory, group string) ([]string, error) {
	descendants := make([]string, 0)
	decendantsPager := client.NewClient().NewGetDescendantsPager(group, nil)
	for decendantsPager.More() {
		pageResp, err := decendantsPager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list management group descendants: %w", err)
		}

		for _, s := range pageResp.Value {
			if *s.Type == "Microsoft.Management/managementGroups" {
				descendants = append(descendants, *s.Name)
			}
		}
	}
	return descendants, nil
}
