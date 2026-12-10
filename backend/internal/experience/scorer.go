// Package experience holds the deterministic recommendation scorer for
// Phase 8C.5. It is intentionally pure (no DB, no HTTP): eligibility gates
// run in SQL at the call site; this package only ranks eligible candidates
// from pre-fetched signals. Weights are admin-configurable via
// recommendation_settings and renormalized over the signals actually
// available for a given request (cold-start users simply contribute zero
// preference/affinity).
package experience

import (
	"math"
	"sort"
)

// Weights are percentages; missing keys default to zero contribution.
type Weights struct {
	Preference float64 `json:"preference"`
	Distance   float64 `json:"distance"`
	Popularity float64 `json:"popularity"`
	Affinity   float64 `json:"affinity"`
	Review     float64 `json:"review"`
}

func DefaultWeights() Weights {
	return Weights{Preference: 30, Distance: 20, Popularity: 20, Affinity: 20, Review: 10}
}

// Candidate is one eligible entity with its pre-fetched signals.
// All signal fields are normalized expectations:
//   - FavoriteMatch: business category is in the user's favorites.
//   - DistanceM: nil when the caller has no coordinates.
//   - Popularity: completed orders/requests count for the business.
//   - Affinity: user's past interactions with this business/category.
//   - ReviewAvg: 1..5 average, 0 when no reviews exist (signal absent).
type Candidate struct {
	ID              string
	Type            string // business | product | service
	BusinessID      string
	Name            string
	FavoriteMatch   bool
	DistanceM       *float64
	Popularity      int64
	Affinity        int64
	ReviewAvg       float64
	HasReviewSignal bool
}

// Score computes the weighted sum with each signal normalized to [0,1]:
//   - preference: binary favorite-category match
//   - distance: 1 at 0m, decaying to 0 at 10km (no signal when unknown)
//   - popularity: count / max count in the candidate set (log-scaled)
//   - affinity: count / max affinity in the set (log-scaled)
//   - review: avg/5, only when HasReviewSignal
//
// When hasPreferenceData is false (anonymous/opted-out), preference and
// affinity weights contribute zero and the remaining weights renormalize.
func Score(c Candidate, w Weights, maxPopularity, maxAffinity int64, hasPreferenceData bool) float64 {
	var score float64

	if hasPreferenceData && w.Preference > 0 && c.FavoriteMatch {
		score += w.Preference
	}

	if w.Distance > 0 && c.DistanceM != nil {
		d := *c.DistanceM
		if d < 0 {
			d = 0
		}
		if d > 10000 {
			d = 10000
		}
		score += w.Distance * (1 - d/10000)
	}

	if w.Popularity > 0 && maxPopularity > 0 && c.Popularity > 0 {
		score += w.Popularity * logNorm(float64(c.Popularity), float64(maxPopularity))
	}

	if hasPreferenceData && w.Affinity > 0 && maxAffinity > 0 && c.Affinity > 0 {
		score += w.Affinity * logNorm(float64(c.Affinity), float64(maxAffinity))
	}

	if w.Review > 0 && c.HasReviewSignal && c.ReviewAvg > 0 {
		score += w.Review * (c.ReviewAvg / 5)
	}

	return score
}

// Rank sorts candidates by score descending (stable for ties: name asc),
// returning scored copies. Sponsored items must never enter this function —
// they are returned separately by the caller.
type Scored struct {
	Candidate Candidate
	Score     float64
}

func Rank(candidates []Candidate, w Weights, hasPreferenceData bool) []Scored {
	var maxPop, maxAff int64
	for _, c := range candidates {
		if c.Popularity > maxPop {
			maxPop = c.Popularity
		}
		if c.Affinity > maxAff {
			maxAff = c.Affinity
		}
	}
	scored := make([]Scored, 0, len(candidates))
	for _, c := range candidates {
		scored = append(scored, Scored{Candidate: c, Score: Score(c, w, maxPop, maxAff, hasPreferenceData)})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].Candidate.Name < scored[j].Candidate.Name
	})
	return scored
}

func logNorm(v, max float64) float64 {
	if max <= 0 || v <= 0 {
		return 0
	}
	// ln(1+v)/ln(1+max) keeps small counts meaningful without runaway leaders.
	return math.Log1p(v) / math.Log1p(max)
}
