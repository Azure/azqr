// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package servicehealth

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Azure/azqr/internal/graph"
	"github.com/Azure/azqr/internal/plugins"
)

func TestNewServiceHealthScanner(t *testing.T) {
	scanner := NewServiceHealthScanner()
	if scanner == nil {
		t.Fatal("NewServiceHealthScanner() should not return nil")
	}
}

func TestGetMetadata(t *testing.T) {
	scanner := NewServiceHealthScanner()
	metadata := scanner.GetMetadata()

	if metadata.Name != "service-health" {
		t.Errorf("Expected name 'service-health', got '%s'", metadata.Name)
	}

	if metadata.Version != "0.1.0" {
		t.Errorf("Expected version '0.1.0', got '%s'", metadata.Version)
	}

	if metadata.Type != plugins.PluginTypeInternal {
		t.Errorf("Expected type PluginTypeInternal, got %v", metadata.Type)
	}

	if len(metadata.ColumnMetadata) != 6 {
		t.Errorf("Expected 6 column metadata entries, got %d", len(metadata.ColumnMetadata))
	}
}

func TestPluginRegistration(t *testing.T) {
	// Check that the plugin is registered
	scanner, exists := plugins.GetInternalPlugin("service-health")
	if !exists {
		t.Fatal("Plugin 'service-health' should be registered")
	}

	if scanner == nil {
		t.Fatal("Registered scanner should not be nil")
	}

	metadata := scanner.GetMetadata()
	if metadata.Name != "service-health" {
		t.Errorf("Expected registered plugin name 'service-health', got '%s'", metadata.Name)
	}
}

func TestServiceHealthQueries(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"by resource type", serviceHealthQuery, []string{"'ServiceIssue'", "startswith 'Skipped'", "'False Positive'", "LastUpdateTime", "ago(90d)"}},
		{"by service", serviceHealthByServiceQuery, []string{"'ServiceIssue'", "'False Positive'", "LastUpdateTime", "ImpactedService", "ago(90d)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(tt.query, "PlannedMaintenance") {
				t.Error("plugin query must not count planned maintenance")
			}
			for _, want := range tt.want {
				if !strings.Contains(tt.query, want) {
					t.Errorf("query does not contain %q", want)
				}
			}
		})
	}
}

func TestBuildByServiceTable(t *testing.T) {
	tests := []struct {
		name   string
		result *graph.GraphResult
		want   [][]string
	}{
		{"nil result", nil, nil},
		{
			"one row",
			&graph.GraphResult{Data: []json.RawMessage{json.RawMessage(`{"subscriptionId":"sub","impactedService":"Storage","region":"westus2","percentageOfTimeWithoutEvents":99.6,"events":1,"totalHours":8.73}`)}},
			[][]string{{"sub", "Storage", "westus2", "99.60%", "1", "8.73"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildByServiceTable(tt.result)
			if len(got) != len(tt.want)+1 || len(got[0]) != 6 {
				t.Fatalf("got %v, want header plus %v", got, tt.want)
			}
			for i, row := range tt.want {
				if strings.Join(got[i+1], "|") != strings.Join(row, "|") {
					t.Errorf("row %d = %v, want %v", i, got[i+1], row)
				}
			}
		})
	}
}
