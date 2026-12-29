// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package renderers

import (
	"regexp"
	"strings"
)

var (
	embeddedSubscriptionPattern = regexp.MustCompile(
		`(?i)(/subscriptions/)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)
	bareGUIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// MaskEmbeddedSubscriptionIDs masks every /subscriptions/{id} occurrence inside a free-form
// value such as a policy assignment ID or portal link.
func MaskEmbeddedSubscriptionIDs(s string) string {
	if s == "" {
		return s
	}
	return embeddedSubscriptionPattern.ReplaceAllStringFunc(s, func(match string) string {
		return "/subscriptions/" + MaskSubscriptionID(match[len("/subscriptions/"):], true)
	})
}

// MaskPluginCell masks subscription IDs in a plugin table cell: embedded /subscriptions/{id}
// paths anywhere, and a bare GUID when the column header mentions a subscription.
func MaskPluginCell(header, cell string) string {
	cell = MaskEmbeddedSubscriptionIDs(cell)
	if strings.Contains(strings.ToLower(header), "subscription") && bareGUIDPattern.MatchString(cell) {
		return MaskSubscriptionID(cell, true)
	}
	return cell
}

// MaskPluginTable masks subscription IDs in place in every data cell of a plugin table whose
// first row holds the headers.
func MaskPluginTable(table [][]string) {
	if len(table) == 0 {
		return
	}
	for _, row := range table[1:] {
		for i := range row {
			if i < len(table[0]) {
				row[i] = MaskPluginCell(table[0][i], row[i])
			}
		}
	}
}
