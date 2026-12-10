package experience

import "testing"

func ptr(f float64) *float64 { return &f }

func TestRankPrefersFavoriteCategory(t *testing.T) {
	cands := []Candidate{
		{ID: "b1", Name: "Plain Shop", Popularity: 100},
		{ID: "b2", Name: "Fav Shop", FavoriteMatch: true, Popularity: 1},
	}
	ranked := Rank(cands, DefaultWeights(), true)
	if ranked[0].Candidate.ID != "b2" {
		t.Fatalf("favorite-category business should rank first: %+v", ranked)
	}
}

func TestRankColdStartIgnoresAffinityAndPreference(t *testing.T) {
	cands := []Candidate{
		{ID: "b1", Name: "Popular", Popularity: 50, Affinity: 99, FavoriteMatch: true},
		{ID: "b2", Name: "Quiet", Popularity: 5},
	}
	ranked := Rank(cands, DefaultWeights(), false)
	if ranked[0].Candidate.ID != "b1" {
		t.Fatalf("cold-start should rank by popularity: %+v", ranked)
	}
	// b2 (popularity 5/50 log-normed) must score > 0 from popularity alone.
	if ranked[1].Score <= 0 {
		t.Fatalf("popularity signal missing for b2: %+v", ranked[1])
	}
}

func TestRankDistanceDecays(t *testing.T) {
	cands := []Candidate{
		{ID: "near", Name: "Near", DistanceM: ptr(200)},
		{ID: "far", Name: "Far", DistanceM: ptr(9500)},
		{ID: "none", Name: "Unknown"},
	}
	ranked := Rank(cands, DefaultWeights(), false)
	if ranked[0].Candidate.ID != "near" {
		t.Fatalf("near business should rank first: %+v", ranked)
	}
	if ranked[2].Candidate.ID != "none" {
		t.Fatalf("unknown-distance business should rank last vs far: %+v", ranked)
	}
}

func TestRankReviewSignal(t *testing.T) {
	cands := []Candidate{
		{ID: "b1", Name: "Unrated", Popularity: 10},
		{ID: "b2", Name: "Rated", Popularity: 10, ReviewAvg: 5, HasReviewSignal: true},
	}
	ranked := Rank(cands, DefaultWeights(), false)
	if ranked[0].Candidate.ID != "b2" {
		t.Fatalf("review signal should break the tie: %+v", ranked)
	}
}

func TestRankZeroWeightsStableByName(t *testing.T) {
	cands := []Candidate{
		{ID: "z", Name: "Zeta"},
		{ID: "a", Name: "Alpha"},
	}
	ranked := Rank(cands, Weights{}, true)
	if ranked[0].Candidate.ID != "a" {
		t.Fatalf("zero weights should fall back to name order: %+v", ranked)
	}
}

func TestScoreNoSignalIsZero(t *testing.T) {
	if s := Score(Candidate{}, DefaultWeights(), 0, 0, true); s != 0 {
		t.Fatalf("empty candidate score=%v, want 0", s)
	}
}
