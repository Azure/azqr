// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package main

import (
	"bytes"
	"go/format"
	"testing"
)

func TestGenerateLatencyFileIsGofmtFormatted(t *testing.T) {
	matrix := map[string]map[string]float64{
		"westeurope": {"northeurope": 12.5, "eastus": 80},
		"eastus":     {"westeurope": 80},
	}
	clusters := map[string]string{"westeurope": "europe", "eastus": "americas", "japaneast": "asia"}

	src, err := generateLatencyFile(matrix, clusters, "https://example.test/latency", "https://example.test/regions")
	if err != nil {
		t.Fatalf("generateLatencyFile() error = %v", err)
	}
	formatted, err := format.Source(src)
	if err != nil {
		t.Fatalf("format.Source() error = %v", err)
	}
	if !bytes.Equal(src, formatted) {
		t.Error("generated source is not gofmt-formatted")
	}
}
