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
		return nil, newError(ErrNotFound, "resource %q not found in session %q", resourceID, id)
	}
	out := &ResourceDetail{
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

// unmaskSourceResourceID resolves a masked resource ID that only appears in the Advisor,
// Defender recommendation, or Azure Policy tables (unmaskResourceID searches discovered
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
