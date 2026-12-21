// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"strings"

	"github.com/Azure/azqr/internal/store"
)

func (s *impl) ResourceDetail(ctx context.Context, id, resourceID string) (*ResourceDetail, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	if resourceID == "" {
		return nil, newError(ErrInvalidArgument, "resource id is required")
	}
	if _, err := st.GetSession(ctx, id); err != nil {
		return nil, translate(err)
	}
	stored := s.unmaskResourceID(ctx, st, id, resourceID)
	if stored == resourceID {
		stored = s.unmaskSourceResourceID(ctx, st, id, resourceID)
	}
	f, err := st.LoadResourceFindings(ctx, id, stored)
	if err != nil {
		return nil, translate(err)
	}
	if f.Empty() {
		// Child resources (record sets, sub-resources) are not inventoried; show the parent instead.
		if parent := parentResourceID(stored); parent != "" {
			return s.ResourceDetail(ctx, id, parent)
		}
		return nil, newError(ErrNotFound, "resource %q not found in session %q", resourceID, id)
	}
	out := &ResourceDetail{
		ResourceID:      s.mask.resourceID(stored),
		Recommendations: make([]Recommendation, 0, len(f.Recommendations)),
		Advisor:         make([]AdvisorRecommendation, 0, len(f.Advisor)),
		Defender:        make([]DefenderRecommendation, 0, len(f.Defender)),
		Policy:          make([]PolicyResult, 0, len(f.Policy)),
	}
	if f.Resource != nil {
		r := resourceDTO(s.mask.resource(f.Resource))
		out.Resource = &r
	}
	for _, r := range f.Recommendations {
		out.Recommendations = append(out.Recommendations, recommendationDTO(s.mask.graphResult(r)))
	}
	for _, a := range f.Advisor {
		out.Advisor = append(out.Advisor, s.mask.advisor(a))
	}
	for _, d := range f.Defender {
		out.Defender = append(out.Defender, s.mask.defenderRecommendation(d))
	}
	for _, p := range f.Policy {
		out.Policy = append(out.Policy, s.mask.policy(p))
	}
	return out, nil
}

// unmaskSourceResourceID resolves a masked resource ID that only appears in the recommendation,
// Advisor, Defender recommendation, or Azure Policy tables (unmaskResourceID searches discovered
// resources only). Values that are not masked, or match nothing, are passed through.
func (s *impl) unmaskSourceResourceID(ctx context.Context, st *store.Store, sessionID, value string) string {
	if !s.mask.on || !isMaskedResourceID(value) || len(value) <= maskedResourceIDPrefixLength {
		return value
	}
	candidates, err := st.FindSourceResourceIDs(ctx, sessionID, value[maskedResourceIDPrefixLength:])
	if err != nil {
		return value
	}
	for _, c := range candidates {
		if strings.EqualFold(s.mask.resourceID(c), value) || strings.EqualFold(s.mask.embedded(c), value) {
			return c
		}
	}
	return value
}

// parentResourceID returns the ARM ID of the parent of a child resource, such as a DNS record
// set under a zone, by dropping its trailing type/name pair. It returns "" for IDs that are
// not child resources.
func parentResourceID(resourceID string) string {
	parts := strings.Split(strings.Trim(resourceID, "/"), "/")
	// subscriptions/{s}/resourceGroups/{rg}/providers/{ns}/{type}/{name} is a top-level resource.
	if len(parts) < 10 || !strings.EqualFold(parts[0], "subscriptions") || !strings.EqualFold(parts[4], "providers") {
		return ""
	}
	return "/" + strings.Join(parts[:len(parts)-2], "/")
}
