// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import "testing"

func TestParentResourceID(t *testing.T) {
	const zone = "/subscriptions/s/resourcegroups/rg/providers/microsoft.network/privatednszones/privatelink.blob.core.windows.net"
	tests := []struct{ name, in, want string }{
		{"record set", zone + "/A/stfdyama3930", zone},
		{"nested child", zone + "/A/x/y/z", zone + "/A/x"},
		{"top level", zone, ""},
		{"resource group", "/subscriptions/s/resourcegroups/rg", ""},
		{"masked", "azqr-masked-1234", ""},
	}
	for _, tt := range tests {
		if got := parentResourceID(tt.in); got != tt.want {
			t.Errorf("%s: parentResourceID(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}
