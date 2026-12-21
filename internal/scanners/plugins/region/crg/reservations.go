// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package crg

import (
	"context"
	"strings"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v6"
	"github.com/rs/zerolog/log"
)

// fetchGroupReservations returns the reservations of a single capacity reservation group.
func fetchGroupReservations(ctx context.Context, crClient *armcompute.CapacityReservationsClient, crgItem *armcompute.CapacityReservationGroup, subscriptionID, subscriptionName string) []ReservationEntry {
	var entries []ReservationEntry
	rg := models.GetResourceGroupFromResourceID(*crgItem.ID)
	log.Debug().Msgf("Fetching reservations for CRG %s/%s", rg, *crgItem.Name)

	crPager := crClient.NewListByCapacityReservationGroupPager(rg, *crgItem.Name, nil)
	for crPager.More() {
		crPage, err := crPager.NextPage(ctx)
		if err != nil {
			log.Warn().Err(err).Msgf("Skipping reservations for CRG %s: API error", *crgItem.Name)
			plugins.ReportPartial(ctx, "capacity reservations for group %s in subscription %s could not be listed: %v", *crgItem.Name, subscriptionID, err)
			break
		}
		for _, crSummary := range crPage.Value {
			if crSummary.Name == nil {
				continue
			}
			// Fetch instance view separately to get VirtualMachinesAllocated utilization data.
			cr, err := crClient.Get(ctx, rg, *crgItem.Name, *crSummary.Name,
				&armcompute.CapacityReservationsClientGetOptions{
					Expand: to.Ptr(armcompute.CapacityReservationInstanceViewTypesInstanceView),
				})
			if err != nil {
				log.Warn().Err(err).Msgf("Skipping reservation %s in CRG %s: Get error", *crSummary.Name, *crgItem.Name)
				continue
			}
			entries = append(entries, buildReservationEntry(crgItem, rg, cr.CapacityReservation, subscriptionID, subscriptionName))
		}
	}
	return entries
}

// buildReservationEntry converts a capacity reservation (with instance view) into a ReservationEntry.
func buildReservationEntry(crgItem *armcompute.CapacityReservationGroup, rg string, cr armcompute.CapacityReservation, subscriptionID, subscriptionName string) ReservationEntry {
	reserved := 0
	if cr.SKU != nil && cr.SKU.Capacity != nil {
		reserved = int(*cr.SKU.Capacity)
	}

	allocated := 0
	if cr.Properties != nil &&
		cr.Properties.InstanceView != nil &&
		cr.Properties.InstanceView.UtilizationInfo != nil {
		allocated = len(cr.Properties.InstanceView.UtilizationInfo.VirtualMachinesAllocated)
	}
	available := reserved - allocated

	var status ReservationStatus
	switch {
	case allocated == 0:
		status = StatusIdle
	case available < 0:
		status = StatusOverAllocated
	case available == 0:
		status = StatusAtCapacity
	default:
		status = StatusAvailable
	}

	location := ""
	if crgItem.Location != nil {
		location = strings.ToLower(*crgItem.Location)
	}
	crName := ""
	if cr.Name != nil {
		crName = *cr.Name
	}
	skuName := ""
	if cr.SKU != nil && cr.SKU.Name != nil {
		skuName = *cr.SKU.Name
	}

	return ReservationEntry{
		SubscriptionID:   subscriptionID,
		SubscriptionName: subscriptionName,
		ResourceGroup:    rg,
		CRGName:          *crgItem.Name,
		ReservationName:  crName,
		Location:         location,
		SKU:              skuName,
		Reserved:         reserved,
		Allocated:        allocated,
		Available:        available,
		Status:           status,
	}
}
