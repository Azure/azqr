// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

func TestLoadPostureScore(t *testing.T) {
	const (
		vm1     = "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
		vm2     = "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm2"
		vm3     = "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm3"
		unknown = "/subscriptions/sub1"
	)
	finding := func(rid, resID string, cat models.RecommendationCategory) *models.GraphResult {
		return &models.GraphResult{RecommendationID: rid, ResourceID: resID, Category: cat, Impact: models.ImpactHigh, Source: "APRL"}
	}
	resources := []*models.Resource{{ID: vm1, Name: "vm1"}, {ID: vm2, Name: "vm2"}, {ID: vm3, Name: "vm3"}}

	tests := []struct {
		name      string
		resources []*models.Resource
		graph     []*models.GraphResult
		want      *PostureScore
	}{
		{
			name: "none impacted", resources: resources,
			want: &PostureScore{Overall: 100, HealthyResources: 3, TotalResources: 3, ByCategory: []CategoryScore{}},
		},
		{
			name: "some impacted, case-insensitive and de-duplicated", resources: resources,
			graph: []*models.GraphResult{
				finding("sec-1", vm1, models.CategorySecurity),
				finding("sec-2", "/SUBSCRIPTIONS/SUB1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/VM1", models.CategorySecurity),
				finding("gov-1", vm1, models.CategoryGovernance),
				finding("gov-1", vm2, models.CategoryGovernance),
			},
			want: &PostureScore{Overall: 33.3, HealthyResources: 1, TotalResources: 3, ByCategory: []CategoryScore{
				{Category: string(models.CategoryGovernance), Score: 33.3, UnhealthyResources: 2},
				{Category: string(models.CategorySecurity), Score: 66.7, UnhealthyResources: 1},
			}},
		},
		{
			name: "finding on an unknown resource is ignored", resources: resources,
			graph: []*models.GraphResult{finding("sub-1", unknown, models.CategorySecurity)},
			want:  &PostureScore{Overall: 100, HealthyResources: 3, TotalResources: 3, ByCategory: []CategoryScore{}},
		},
		{
			name: "SLA ignored", resources: resources,
			graph: []*models.GraphResult{finding("sla-1", vm1, models.CategorySLA), finding("sec-1", vm2, models.CategorySecurity)},
			want: &PostureScore{Overall: 66.7, HealthyResources: 2, TotalResources: 3, ByCategory: []CategoryScore{
				{Category: string(models.CategorySecurity), Score: 66.7, UnhealthyResources: 1},
			}},
		},
		{name: "zero resources", graph: []*models.GraphResult{finding("sec-1", vm1, models.CategorySecurity)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openTestStore(t)
			ctx := context.Background()
			sess, err := s.CreateSession(ctx, SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
			if err != nil {
				t.Fatalf("CreateSession() error = %v", err)
			}
			rec := NewRecorder(s, sess.ID, "test")
			rec.StageCompleted(ctx, &pipeline.ScanContext{ReportData: &renderers.ReportData{Resources: tt.resources}},
				"Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
			rec.StageCompleted(ctx, &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: tt.graph}},
				"Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)

			got, err := s.LoadPostureScore(ctx, sess.ID)
			if err != nil {
				t.Fatalf("LoadPostureScore() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LoadPostureScore() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
