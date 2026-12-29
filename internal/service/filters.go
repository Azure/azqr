// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

// MaxFilterValues caps the number of values a caller may pass for one multi-value filter.
const MaxFilterValues = 50

// NonEmpty returns the non-empty values, or nil when there are none, so an absent argument
// never becomes a filter on the empty string.
func NonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
