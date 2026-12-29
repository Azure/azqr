// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"strings"
	"testing"

	"github.com/Azure/azqr/internal/models"
)

func TestMaskerResourceIDIsCaseInsensitive(t *testing.T) {
	const sub = "11111111-2222-3333-4444-555555555555"
	want := "/subscriptions/xxxxxxxx-xxxx-xxxx-xxxx-xxxxx" + sub[29:] + "/resourceGroups/rg"
	m := masker{on: true}
	for _, prefix := range []string{"/subscriptions/", "/SUBSCRIPTIONS/", "/Subscriptions/"} {
		got := m.resourceID(prefix + sub + "/resourceGroups/rg")
		if got != want {
			t.Errorf("resourceID(%q...) = %q, want %q", prefix, got, want)
		}
		if !isMaskedResourceID(got) {
			t.Errorf("isMaskedResourceID(%q) = false", got)
		}
	}
	if !isMaskedResourceID("/SUBSCRIPTIONS/xxxxxxxx-xxxx-xxxx-xxxx-xxxxx1234567/x") {
		t.Error("isMaskedResourceID must accept an uppercase prefix")
	}
}

func TestMaskerGraphResultMasksParams(t *testing.T) {
	const sub = "11111111-2222-3333-4444-555555555555"
	in := &models.GraphResult{Param1: "/subscriptions/" + sub + "/resourceGroups/rg/providers/Microsoft.Compute/availabilitySets/as", Param2: "plain"}

	got := masker{on: true}.graphResult(in)
	if strings.Contains(got.Param1, sub) || !strings.Contains(got.Param1, "/subscriptions/xxxxxxxx-xxxx-xxxx-xxxx-xxxxx") {
		t.Errorf("Param1 = %q, want masked subscription ID", got.Param1)
	}
	if got.Param2 != "plain" {
		t.Errorf("Param2 = %q, want unchanged", got.Param2)
	}
	if in.Param1 == got.Param1 {
		t.Error("input was mutated")
	}
	if out := (masker{on: false}).graphResult(in); out.Param1 != in.Param1 {
		t.Errorf("unmasked Param1 = %q, want unchanged", out.Param1)
	}
}
