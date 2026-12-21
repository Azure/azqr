// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"strings"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
)

const (
	subscriptionIDLength = 36
	maskedSubscription   = "xxxxxxxx-xxxx-xxxx-xxxx-xxxxx"
	resourceIDPrefix     = "/subscriptions/"
	// maskedResourceIDPrefixLength is the length of "/subscriptions/{id}" in a resource ID.
	maskedResourceIDPrefixLength = len(resourceIDPrefix) + subscriptionIDLength
)

// masker applies the exporters' subscription ID masking to DTO fields. Values that cannot
// contain a subscription ID (too short, or not a /subscriptions/ resource ID) pass through
// unchanged instead of being blanked as the exporters do for malformed input.
type masker struct{ on bool }

func (m masker) subscription(id string) string {
	if !m.on || len(id) < subscriptionIDLength {
		return id
	}
	return renderers.MaskSubscriptionID(id, true)
}

func (m masker) resourceID(id string) string {
	if !m.on || !hasResourceIDPrefix(id) || len(id) < maskedResourceIDPrefixLength {
		return id
	}
	// ARM IDs are case-insensitive but the exporter helper requires the lowercase prefix.
	return renderers.MaskSubscriptionIDInResourceID(resourceIDPrefix+id[len(resourceIDPrefix):], true)
}

// isMaskedResourceID reports whether id carries the masked subscription placeholder.
func isMaskedResourceID(id string) bool {
	return len(id) >= len(resourceIDPrefix+maskedSubscription) &&
		strings.EqualFold(id[:len(resourceIDPrefix+maskedSubscription)], resourceIDPrefix+maskedSubscription)
}

func hasResourceIDPrefix(id string) bool {
	return len(id) >= len(resourceIDPrefix) && strings.EqualFold(id[:len(resourceIDPrefix)], resourceIDPrefix)
}

func (m masker) resource(r *models.Resource) *models.Resource {
	if !m.on || r == nil {
		return r
	}
	c := *r
	c.ID = m.resourceID(c.ID)
	c.SubscriptionID = m.subscription(c.SubscriptionID)
	return &c
}

func (m masker) graphResult(r *models.GraphResult) *models.GraphResult {
	if !m.on || r == nil {
		return r
	}
	c := *r
	c.ResourceID = m.resourceID(c.ResourceID)
	c.SubscriptionID = m.subscription(c.SubscriptionID)
	c.Param1, c.Param2, c.Param3 = m.embedded(c.Param1), m.embedded(c.Param2), m.embedded(c.Param3)
	c.Param4, c.Param5 = m.embedded(c.Param4), m.embedded(c.Param5)
	return &c
}
