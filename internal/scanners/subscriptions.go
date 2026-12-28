package scanners

import (
	"context"
	"fmt"
	"slices"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
	"github.com/rs/zerolog/log"
)

// SubcriptionDiscovery lists subscriptions.
type SubcriptionDiscovery struct{}

// ListSubscriptions returns the subscriptions, keyed by ID, that pass the filters.
func (sc *SubcriptionDiscovery) ListSubscriptions(ctx context.Context, cred azcore.TokenCredential, subscriptions []string, filters *models.Filters, options *arm.ClientOptions) (map[string]string, error) {
	client, err := armsubscription.NewSubscriptionsClient(cred, options)
	if err != nil {
		return nil, fmt.Errorf("failed to create subscriptions client: %w", err)
	}

	resultPager := client.NewListPager(nil)

	subs := make([]*armsubscription.Subscription, 0, 10)
	for resultPager.More() {
		pageResp, err := resultPager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list subscriptions: %w", err)
		}

		for _, s := range pageResp.Value {
			if s.State != to.Ptr(armsubscription.SubscriptionStateDisabled) &&
				s.State != to.Ptr(armsubscription.SubscriptionStateDeleted) {
				subs = append(subs, s)
			}
		}
	}

	result := map[string]string{}
	for _, s := range subs {
		sid := *s.SubscriptionID
		// If subscriptions is empty run the filter on all subscriptions.
		// If Subscriptions is not empty exclude all subscriptions except the ones specified.
		if len(subscriptions) == 0 || slices.Contains(subscriptions, sid) {
			if filters.Azqr.IsSubscriptionExcluded(sid) {
				log.Info().Msgf("Skipping subscriptions/...%s", models.MaskSubscriptionID(sid))
				continue
			}
			result[sid] = *s.DisplayName
		}
	}

	return result, nil
}
