// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package crg fetches Azure Capacity Reservation Group inventory for migration planning.
// It uses the armcompute SDK clients:
//
//  1. List CRGs:         CapacityReservationGroupsClient.NewListBySubscriptionPager
//  2. List reservations: CapacityReservationsClient.NewListByCapacityReservationGroupPager (with instanceView expand)
package crg

import (
	"context"
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v6"
	"github.com/rs/zerolog/log"
)

// ReservationStatus classifies the utilisation of one capacity reservation.
type ReservationStatus string

// Reservation utilisation statuses.
const (
	StatusIdle          ReservationStatus = "Idle"           // reserved but no VMs allocated
	StatusAvailable     ReservationStatus = "Available"      // some capacity in use, headroom remains
	StatusAtCapacity    ReservationStatus = "At-Capacity"    // fully utilised, no free slots
	StatusOverAllocated ReservationStatus = "Over-Allocated" // allocated instances exceed reserved count
)

// ReservationEntry is one capacity reservation inside a CRG.
type ReservationEntry struct {
	SubscriptionID   string
	SubscriptionName string
	ResourceGroup    string
	CRGName          string
	ReservationName  string
	Location         string
	SKU              string
	Reserved         int // sku.capacity
	Allocated        int // len(instanceView.utilizationInfo.virtualMachinesAllocated)
	Available        int // Reserved - Allocated
	Status           ReservationStatus
}

// ─── Fetch ───────────────────────────────────────────────────────────────────

// FetchReservations returns all capacity reservations for a subscription.
// Returns an empty slice (not an error) when the subscription has no CRGs.
func FetchReservations(ctx context.Context, cred azcore.TokenCredential, clientOpts *arm.ClientOptions, subscriptionID, subscriptionName string) ([]ReservationEntry, error) {
	crgClient, err := armcompute.NewCapacityReservationGroupsClient(subscriptionID, cred, clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create CRG client for %s: %w", subscriptionID, err)
	}
	crClient, err := armcompute.NewCapacityReservationsClient(subscriptionID, cred, clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create capacity reservations client for %s: %w", subscriptionID, err)
	}

	var entries []ReservationEntry
	pager := crgClient.NewListBySubscriptionPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("CRG list error for %s: %w", subscriptionID, err)
		}
		for _, crgItem := range page.Value {
			if crgItem.ID == nil || crgItem.Name == nil {
				continue
			}
			entries = append(entries, fetchGroupReservations(ctx, crClient, crgItem, subscriptionID, subscriptionName)...)
		}
	}

	log.Debug().Msgf("Fetched %d capacity reservations for subscription %s", len(entries), subscriptionID)
	return entries, nil
}
