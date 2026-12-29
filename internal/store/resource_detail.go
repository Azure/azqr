// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Azure/azqr/internal/models"
)

// ResourceFindings is one resource with every finding recorded for it in a session. Resource
// is nil when the ID is not a discovered (non-excluded) resource but has findings.
type ResourceFindings struct {
	Resource        *models.Resource
	Recommendations []*models.GraphResult
	Advisor         []*models.AdvisorResult
	Defender        []*models.DefenderRecommendation
	Policy          []*models.AzurePolicyResult
}

// Empty reports whether neither the resource nor any finding was found.
func (f *ResourceFindings) Empty() bool {
	return f.Resource == nil && len(f.Recommendations) == 0 && len(f.Advisor) == 0 &&
		len(f.Defender) == 0 && len(f.Policy) == 0
}

// findingSourceTables are the per-resource result tables searched by FindSourceResourceIDs.
var findingSourceTables = []string{"recommendation_results", "advisor_results", "defender_recommendations", "azure_policy_results"}

// LoadResourceFindings returns the resource row and its recommendation, Advisor, Defender
// recommendation, and Azure Policy rows, matching resourceID case-insensitively. Each list is
// ordered like its source list's default sort. Missing data yields empty lists, not an error.
func (s *Store) LoadResourceFindings(ctx context.Context, sessionID, resourceID string) (*ResourceFindings, error) {
	w := &whereBuilder{}
	w.equalFold("resource_id", resourceID)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(resourceSelectColumns+` AND excluded = 0`+w.sql()+` ORDER BY resource_id LIMIT 1`),
		sessionIDArgs(sessionID, w)...)
	if err != nil {
		return nil, fmt.Errorf("load resource %q in session %q: %w", resourceID, sessionID, err)
	}
	resources, err := collectRows(rows, scanResourceRow)
	if err != nil {
		return nil, fmt.Errorf("load resource %q in session %q: %w", resourceID, sessionID, err)
	}
	out := &ResourceFindings{}
	if len(resources) > 0 {
		out.Resource = resources[0]
	}
	if out.Recommendations, err = s.ListResultsForResource(ctx, sessionID, resourceID); err != nil {
		return nil, err
	}
	if out.Advisor, err = listSourceForResource(ctx, s, advisorSpec, sessionID, resourceID); err != nil {
		return nil, err
	}
	if out.Defender, err = listSourceForResource(ctx, s, defenderRecommendationSpec, sessionID, resourceID); err != nil {
		return nil, err
	}
	if out.Policy, err = listSourceForResource(ctx, s, policySpec, sessionID, resourceID); err != nil {
		return nil, err
	}
	return out, nil
}

// listSourceForResource returns every row of spec's table whose resource_id matches resourceID
// case-insensitively, in the table's default sort order. The set is bounded by the number of
// findings a single resource can have.
func listSourceForResource[T any](ctx context.Context, s *Store, spec sourceSpec[T], sessionID, resourceID string) ([]T, error) {
	w := &whereBuilder{}
	w.equalFold("resource_id", resourceID)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT `+spec.columns+` FROM `+spec.table+` WHERE session_id = ?`+w.sql()+
		` ORDER BY `+spec.sorts[""]+` ASC, `+spec.tieBreak), sessionIDArgs(sessionID, w)...)
	if err != nil {
		return nil, fmt.Errorf("list %s for resource %q in session %q: %w", spec.label, resourceID, sessionID, err)
	}
	items, err := collectRows(rows, spec.scan)
	if err != nil {
		return nil, fmt.Errorf("list %s for resource %q in session %q: %w", spec.label, resourceID, sessionID, err)
	}
	return items, nil
}

// FindSourceResourceIDs returns the distinct resource IDs in the recommendation, Advisor, Defender
// recommendation, and Azure Policy tables that contain search (case-insensitively), up to
// MaxResultPageSize. It narrows candidates when resolving a masked ID that is not a
// discovered resource.
func (s *Store) FindSourceResourceIDs(ctx context.Context, sessionID, search string) ([]string, error) {
	if search == "" {
		return nil, errors.New("find source resource ids: search is required")
	}
	parts := make([]string, 0, len(findingSourceTables))
	args := make([]any, 0, 2*len(findingSourceTables)+1)
	for _, table := range findingSourceTables {
		parts = append(parts, `SELECT resource_id FROM `+table+
			` WHERE session_id = ? AND LOWER(resource_id) LIKE ? ESCAPE '\'`)
		args = append(args, sessionID, likePattern(search))
	}
	args = append(args, MaxResultPageSize)
	query := `SELECT DISTINCT resource_id FROM (` + strings.Join(parts, ` UNION `) +
		`) ids ORDER BY resource_id LIMIT ?`
	return s.queryStrings(ctx, query, "source resource ids", args...)
}
