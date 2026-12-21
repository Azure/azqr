// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package to provides small pointer and string conversion helpers.
package to

// Ptr returns a pointer to e.
func Ptr[E any](e E) *E {
	return &e
}
