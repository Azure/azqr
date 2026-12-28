// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/Azure/azqr/internal/scanners"
	"github.com/rs/zerolog/log"
)

// SubscriptionDiscoveryStage discovers subscriptions to scan.
type SubscriptionDiscoveryStage struct {
	*BaseStage
}

// NewSubscriptionDiscoveryStage creates the subscription discovery stage.
func NewSubscriptionDiscoveryStage() *SubscriptionDiscoveryStage {
	return &SubscriptionDiscoveryStage{
		BaseStage: NewBaseStage("Subscription Discovery", true),
	}
}

// Execute runs the subscription discovery stage.
func (s *SubscriptionDiscoveryStage) Execute(ctx context.Context, sc *ScanContext) error {
	params := sc.Params

	if len(params.ManagementGroups) > 0 {
		scanner := scanners.ManagementGroupDiscovery{}
		subs, err := scanner.ListSubscriptions(
			ctx,
			sc.Cred,
			params.ManagementGroups,
			params.Filters,
			sc.ClientOptions,
		)
		if err != nil {
			return err
		}
		sc.Subscriptions = subs
	} else {
		scanner := scanners.SubcriptionDiscovery{}
		subs, err := scanner.ListSubscriptions(
			ctx,
			sc.Cred,
			params.Subscriptions,
			params.Filters,
			sc.ClientOptions,
		)
		if err != nil {
			return err
		}
		sc.Subscriptions = subs
	}

	log.Info().
		Int("subscriptions", len(sc.Subscriptions)).
		Msg("Discovered subscriptions")

	ids := make([]string, 0, len(sc.Subscriptions))
	for id := range sc.Subscriptions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, ",")))
	sc.ReportData.ScopeID = hex.EncodeToString(sum[:])

	return nil
}
