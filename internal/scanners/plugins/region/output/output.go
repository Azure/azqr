// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package output builds the result sheets of the region selector plugin.
package output

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/scanners/plugins/region/sku"
	"github.com/Azure/azqr/internal/scanners/plugins/region/types"
	"github.com/Azure/azqr/internal/skus"
)

// safeSheetName truncates s to the 31-character maximum allowed by Excel sheet names.
func safeSheetName(s string) string {
	const maxLen = 31
	runes := []rune(s)
	if len(runes) > maxLen {
		return string(runes[:maxLen])
	}
	return s
}

// BuildSvcAvailSheets generates one ExternalPluginOutput per unique target region containing
// per-resource-type and per-SKU availability, mirroring the SvcAvail_<Region> sheets from
// the AzRegionSelection PowerShell toolkit.
func BuildSvcAvailSheets(allResults []types.RegionComparison, inventory *types.ResourceInventory) []plugins.ExternalPluginOutput {
	if inventory == nil || len(allResults) == 0 {
		return nil
	}

	// Collect unique target regions (preserve insertion order via a slice + set)
	seenTargets := map[string]bool{}
	targetRegions := []string{}
	for _, r := range allResults {
		if !seenTargets[r.TargetRegion] {
			seenTargets[r.TargetRegion] = true
			targetRegions = append(targetRegions, r.TargetRegion)
		}
	}
	sort.Strings(targetRegions)

	// Pre-compute: for each resource type, which source regions contain it?
	implRegionsByType := map[string][]string{}
	for region, types := range inventory.ResourceTypesByRegion {
		for rt := range types {
			implRegionsByType[rt] = append(implRegionsByType[rt], region)
		}
	}
	for rt := range implRegionsByType {
		sort.Strings(implRegionsByType[rt])
	}

	sheets := make([]plugins.ExternalPluginOutput, 0, len(targetRegions))

	for _, targetRegion := range targetRegions {
		avail := collectTargetAvailability(allResults, targetRegion)

		rows := [][]string{{
			"ResourceType",
			"ResourceCount",
			"ImplementedRegions",
			"SKUCount",
			"SKU",
			"SKU available",
			"SKU zone-restricted",
			"Service available",
		}}

		// Sort resource types for deterministic output
		sortedTypes := make([]string, 0, len(inventory.ResourceTypes))
		for rt := range inventory.ResourceTypes {
			sortedTypes = append(sortedTypes, rt)
		}
		sort.Strings(sortedTypes)

		for _, rt := range sortedTypes {
			rows = append(rows, buildSvcAvailRow(rt, inventory, implRegionsByType, avail))
		}

		sheets = append(sheets, plugins.ExternalPluginOutput{
			SheetName:   safeSheetName("Svc Avail " + targetRegion),
			Description: "Service and SKU availability for target region: " + targetRegion,
			Table:       rows,
		})
	}

	return sheets
}

// targetAvailability aggregates availability findings across all comparisons to one target region.
type targetAvailability struct {
	missingType    map[string]bool
	missingSKU     map[string]bool
	unknownType    map[string]bool
	unknownSKU     map[string]bool
	zoneRestricted map[string]bool
}

// collectTargetAvailability aggregates missing, restricted, and zone-restricted resource types/SKUs
// across all comparisons to targetRegion.
func collectTargetAvailability(allResults []types.RegionComparison, targetRegion string) targetAvailability {
	avail := targetAvailability{
		missingType:    map[string]bool{},
		missingSKU:     map[string]bool{},
		unknownType:    map[string]bool{},
		unknownSKU:     map[string]bool{},
		zoneRestricted: map[string]bool{},
	}
	offeredSKUSet := map[string]bool{}
	for _, comp := range allResults {
		if comp.TargetRegion != targetRegion {
			continue
		}
		for _, t := range comp.MissingResourceTypes {
			avail.missingType[strings.ToLower(t)] = true
		}
		for _, s := range comp.OfferedSKUs {
			offeredSKUSet[strings.ToLower(s)] = true
		}
		for _, t := range comp.UnknownResourceTypes {
			avail.unknownType[strings.ToLower(t)] = true
		}
		for _, s := range comp.MissingSKUs {
			// Failed lookups are recorded as "type:sku (unknown)".
			if key, isUnknown := strings.CutSuffix(s, " (unknown)"); isUnknown {
				avail.unknownSKU[strings.ToLower(key)] = true
				continue
			}
			avail.missingSKU[strings.ToLower(s)] = true
		}
		for _, s := range comp.ZoneRestrictedSKUs {
			// ZoneRestrictedSKUs entries may include zone detail, e.g.
			// "microsoft.compute/virtualmachines:Standard_D4s_v3 (zones blocked: 1,2)".
			// Strip the zone detail for set-membership checks.
			key := strings.ToLower(strings.SplitN(s, " (zones", 2)[0])
			avail.zoneRestricted[key] = true
		}
	}

	// A SKU that any subscription lists is offered in the region; absence or failed lookups
	// in other subscriptions must not outvote it.
	for k := range offeredSKUSet {
		delete(avail.missingSKU, k)
		delete(avail.unknownSKU, k)
	}
	return avail
}

// buildSvcAvailRow builds the availability row for one resource type.
func buildSvcAvailRow(rt string, inventory *types.ResourceInventory, implRegionsByType map[string][]string, avail targetAvailability) []string {
	count := inventory.ResourceTypes[rt]

	serviceAvail := "Available"
	if avail.missingType[strings.ToLower(rt)] {
		serviceAvail = "Not available"
	} else if avail.unknownType[strings.ToLower(rt)] {
		serviceAvail = "Unknown"
	}

	implRegionsStr := strings.Join(implRegionsByType[strings.ToLower(rt)], ", ")

	skuSet := inventory.SKUsByType[rt]
	skuCount := len(skuSet)

	if skuCount == 0 {
		return []string{rt, strconv.Itoa(count), implRegionsStr, "0", "N/A", "N/A", "N/A", serviceAvail}
	}

	// One row per resource type; only affected SKUs are shown in the SKU column.
	skuNames := make([]string, 0, skuCount)
	for s := range skuSet {
		skuNames = append(skuNames, s)
	}
	sort.Strings(skuNames)

	missingSKUNames := make([]string, 0)
	unknownSKUNames := make([]string, 0)
	zoneRestrictedSKUNames := make([]string, 0)
	for _, skuName := range skuNames {
		key := strings.ToLower(rt + ":" + skuName)
		if avail.missingSKU[key] {
			missingSKUNames = append(missingSKUNames, skuName)
		}
		if avail.unknownSKU[key] && !avail.missingSKU[key] {
			unknownSKUNames = append(unknownSKUNames, skuName)
		}
		if avail.zoneRestricted[key] {
			zoneRestrictedSKUNames = append(zoneRestrictedSKUNames, skuName)
		}
	}

	allSKUsAvail := "Available"
	skuDisplay := strings.Join(skuNames, ", ")
	var zoneRestrictedDisplay string
	if sku.Get(rt) == nil {
		// No SKU availability API configured — cannot determine SKU status.
		allSKUsAvail = "N/A"
		zoneRestrictedDisplay = "N/A"
	} else {
		if len(missingSKUNames) > 0 {
			allSKUsAvail = "Not available"
			skuDisplay = strings.Join(missingSKUNames, ", ")
		} else if len(unknownSKUNames) > 0 {
			allSKUsAvail = "Unknown"
			skuDisplay = strings.Join(unknownSKUNames, ", ")
		}
		if len(zoneRestrictedSKUNames) > 0 {
			zoneRestrictedDisplay = strings.Join(zoneRestrictedSKUNames, ", ")
		}
	}

	return []string{rt, strconv.Itoa(count), implRegionsStr, strconv.Itoa(skuCount), skuDisplay, allSKUsAvail, zoneRestrictedDisplay, serviceAvail}
}

// BuildCostComparisonSheet generates a single ExternalPluginOutput with per-meter retail pricing
// across all regions, mirroring the CostComparison sheet from the AzRegionSelection PowerShell toolkit.
func BuildCostComparisonSheet(costData *types.CostComparisonData) *plugins.ExternalPluginOutput {
	if costData == nil || len(costData.MeterInputs) == 0 {
		return nil
	}

	// Collect all regions present in the pricing map
	regionSet := map[string]bool{}
	for _, regionPricing := range costData.RegionPricing {
		for region := range regionPricing {
			regionSet[region] = true
		}
	}
	if len(regionSet) == 0 {
		return nil
	}
	regions := make([]string, 0, len(regionSet))
	for r := range regionSet {
		regions = append(regions, r)
	}
	sort.Strings(regions)

	metaMap := buildMeterMeta(costData)

	// Build header: fixed columns + one RetailPrice column per region
	header := []string{"MeterId", "ServiceName", "MeterName", "ProductName", "SKUName"}
	for _, r := range regions {
		header = append(header, r+"-RetailPrice")
	}

	rows := [][]string{header}

	// One row per meter (sorted by meterID for determinism)
	sortedMeters := make([]types.MeterCostData, len(costData.MeterInputs))
	copy(sortedMeters, costData.MeterInputs)
	sort.Slice(sortedMeters, func(i, j int) bool {
		return sortedMeters[i].MeterID < sortedMeters[j].MeterID
	})

	for _, meter := range sortedMeters {
		serviceName := ""
		productName := ""
		if meta, ok := metaMap[meter.MeterID]; ok {
			serviceName = meta.serviceName
			productName = meta.productName
		}

		row := []string{meter.MeterID, serviceName, meter.MeterName, productName, meter.SkuName}
		for _, region := range regions {
			price := ""
			if pricing, ok := costData.RegionPricing[meter.MeterID]; ok {
				if p, ok := pricing[region]; ok && p > 0 {
					price = fmt.Sprintf("%.4f", p)
				}
			}
			row = append(row, price)
		}
		rows = append(rows, row)
	}

	return &plugins.ExternalPluginOutput{
		SheetName:   "CostComparison",
		Description: "Retail price comparison for resource meters across Azure regions",
		Table:       rows,
	}
}

type meterMeta struct {
	serviceName string
	productName string
}

// buildMeterMeta builds a lookup: meterID → (ServiceName, ProductName) from PriceItems.
func buildMeterMeta(costData *types.CostComparisonData) map[string]meterMeta {
	metaMap := map[string]meterMeta{}
	for _, item := range costData.PriceItems {
		for _, meter := range costData.MeterInputs {
			if meter.MeterName == item.MeterName &&
				meter.ProductID == item.ProductID &&
				meter.SkuName == item.SkuName {
				if _, exists := metaMap[meter.MeterID]; !exists {
					metaMap[meter.MeterID] = meterMeta{
						serviceName: item.ServiceName,
						productName: item.ProductName,
					}
				}
				break
			}
		}
	}
	return metaMap
}

// BuildInventorySheet converts a resource list into an Inventory ExternalPluginOutput
// using the same column layout as the main scan's inventory.csv.
// When the main scan has already written an "Inventory" sheet to the workbook,
// renderExternalPlugins will detect the duplicate and skip this sheet.
func BuildInventorySheet(resources []*models.Resource, mask bool) plugins.ExternalPluginOutput {
	headers := []string{"Subscription Id", "Resource Group", "Location", "Resource Type", "Resource Name", "Sku Name", "Sku Tier", "Capacity", "Kind", "Resource Id"}
	rows := make([][]string, 0, len(resources)+1)
	rows = append(rows, headers)

	for _, r := range resources {
		capacity := skus.ComputeCapacity(r.SkuName, r.SkuCapacity, strings.EqualFold(r.Type, "microsoft.compute/virtualmachinescalesets"))

		rows = append(rows, []string{
			renderers.MaskSubscriptionID(r.SubscriptionID, mask),
			r.ResourceGroup,
			r.Location,
			r.Type,
			r.Name,
			r.SkuName,
			r.SkuTier,
			capacity,
			r.Kind,
			renderers.MaskSubscriptionIDInResourceID(r.ID, mask),
		})
	}

	return plugins.ExternalPluginOutput{
		SheetName:   "Inventory",
		Description: "Resource inventory collected during region selection analysis",
		Table:       rows,
	}
}

// BuildCRGSheetFromRows converts crg.ReservationEntry values to the Excel sheet format.
// Accepts interface{} fields to avoid a direct import of the crg package from the excel package.
// Callers pass (subscriptionName, location, rg, crgName, reservationName, sku, reserved, allocated, available, status).
func BuildCRGSheetFromRows(rows [][]string) *plugins.ExternalPluginOutput {
	if len(rows) == 0 {
		return nil
	}
	headers := []string{
		"Subscription", "Region", "Resource Group",
		"CRG Name", "Reservation Name", "SKU",
		"Reserved", "Allocated", "Available", "Status",
	}
	table := make([][]string, 0, len(rows)+1)
	table = append(table, headers)
	table = append(table, rows...)
	return &plugins.ExternalPluginOutput{
		SheetName:   "Capacity Reservations",
		Description: "Capacity Reservation Group inventory for migration planning (idle/at-capacity/over-allocated flags)",
		Table:       table,
	}
}

// QuotaSheetRow is one raw quota entry passed from selection.go to avoid importing the quota package here.
// Fields: Subscription, Region, QuotaType, ResourceName, Current, Limit, Available, HeadroomPct, Status.
type QuotaSheetRow struct {
	Subscription string
	Region       string
	QuotaType    string
	ResourceName string
	Current      int
	Limit        int
	Available    int
	HeadroomPct  float64
	IsNearLimit  bool
	IsOverLimit  bool
}

// BuildQuotaSheet converts collected quota rows into a single "Quota" sheet.
// Returns nil when rows is empty.
func BuildQuotaSheet(rows []QuotaSheetRow) *plugins.ExternalPluginOutput {
	if len(rows) == 0 {
		return nil
	}

	headers := []string{
		"Subscription", "Region", "Quota Type", "Resource",
		"Current", "Limit", "Available", "Headroom %", "Status",
	}
	table := make([][]string, 0, len(rows)+1)
	table = append(table, headers)

	for _, r := range rows {
		status := "OK"
		if r.IsOverLimit {
			status = "At/Over Limit"
		} else if r.IsNearLimit {
			status = "Near Limit"
		}
		table = append(table, []string{
			r.Subscription,
			r.Region,
			r.QuotaType,
			r.ResourceName,
			strconv.Itoa(r.Current),
			strconv.Itoa(r.Limit),
			strconv.Itoa(r.Available),
			fmt.Sprintf("%.1f%%", r.HeadroomPct),
			status,
		})
	}

	return &plugins.ExternalPluginOutput{
		SheetName:   "Quota",
		Description: "VM, network, SQL, App Service, storage, and ARM quota usage per subscription and region",
		Table:       table,
	}
}
