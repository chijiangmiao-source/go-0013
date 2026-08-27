package profile_test

import (
	"testing"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/profile"
)

func TestMatcherSelectsUniqueHighestIntegerScore(t *testing.T) {
	start := time.Unix(1000, 0)
	decision, err := profile.Match([]profile.Profile{
		makeProfile("near", 1, start, 0, 0, profile.QualityA, 120),
		makeProfile("far", 2, start.Add(30*time.Second), 0.02, 0.02, profile.QualityB, 120),
	}, matchConfig(), start, start.Add(time.Minute), []domain.NavPoint{{LatitudeDeg: 0, LongitudeDeg: 0}}, false, 90_000)
	if err != nil {
		t.Fatal(err)
	}
	if decision.SelectedProfileID != "near" || decision.SelectedVersion != 1 || decision.ConfigVersion != 7 {
		t.Fatalf("unexpected decision: %#v", decision)
	}
}

func TestMatcherReportsDepthShortSeparately(t *testing.T) {
	start := time.Unix(1000, 0)
	decision, err := profile.Match([]profile.Profile{
		makeProfile("short", 1, start, 0, 0, profile.QualityA, 70),
	}, matchConfig(), start, start.Add(time.Minute), []domain.NavPoint{{LatitudeDeg: 0, LongitudeDeg: 0}}, false, 90_000)
	if domain.ErrorCode(err) != domain.CodeProfileDepthShort {
		t.Fatalf("expected depth short, got decision=%#v err=%v", decision, err)
	}
	if decision.Candidates[0].CoverageMarginMM >= 0 {
		t.Fatalf("expected negative coverage margin, got %#v", decision.Candidates[0])
	}
}

func TestMatcherReportsNoCoverageAndStableTieOrder(t *testing.T) {
	start := time.Unix(1000, 0)
	_, noCoverageErr := profile.Match([]profile.Profile{
		makeProfile("old", 1, start.Add(-2*time.Hour), 4, 4, profile.QualityA, 120),
	}, matchConfig(), start, start.Add(time.Minute), []domain.NavPoint{{LatitudeDeg: 0, LongitudeDeg: 0}}, false, 90_000)
	if domain.ErrorCode(noCoverageErr) != domain.CodeProfileNoCoverage {
		t.Fatalf("expected no coverage, got %v", noCoverageErr)
	}

	decision, tieErr := profile.Match([]profile.Profile{
		makeProfile("b", 1, start, 0, 0, profile.QualityA, 120),
		makeProfile("a", 1, start, 0, 0, profile.QualityA, 120),
	}, matchConfig(), start, start.Add(time.Minute), []domain.NavPoint{{LatitudeDeg: 0, LongitudeDeg: 0}}, false, 90_000)
	if domain.ErrorCode(tieErr) != domain.CodeProfileTie {
		t.Fatalf("expected tie, got %v", tieErr)
	}
	if decision.Candidates[0].ProfileID != "a" || decision.Candidates[1].ProfileID != "b" {
		t.Fatalf("tie explanations not stably sorted: %#v", decision.Candidates)
	}
}

func TestProfileValidationCreatesImmutableContentHash(t *testing.T) {
	start := time.Unix(1000, 0)
	p, err := profile.Validate(makeProfile("p", 3, start, 0, 0, profile.QualityB, 100), profile.ValidationConfig{MaxSampleGapM: 100, MinSpeedMPS: 1400, MaxSpeedMPS: 1600})
	if err != nil {
		t.Fatal(err)
	}
	if p.ContentHash == "" || p.Version != 3 {
		t.Fatalf("expected content hash and fixed version, got %#v", p)
	}
}

func matchConfig() profile.MatchConfig {
	return profile.MatchConfig{
		Version:            7,
		MaxTimeDistanceMS:  60_000,
		MaxSpaceDistanceMM: 5_000_000,
		MinQuality:         profile.QualityC,
		DepthMarginMM:      10_000,
		TimeWeight:         2,
		SpaceWeight:        2,
		CoverageWeight:     1,
		QualityWeight:      1,
	}
}

func makeProfile(id string, version int, t time.Time, lat float64, lon float64, q profile.Quality, coverage float64) profile.Profile {
	return profile.Profile{
		ID:             id,
		Version:        version,
		Position:       domain.NavPoint{LatitudeDeg: lat, LongitudeDeg: lon},
		CollectedAt:    t,
		ValidFrom:      t.Add(-time.Hour),
		ValidUntil:     t.Add(time.Hour),
		Quality:        q,
		CoverageDepthM: coverage,
		Samples: []profile.Sample{
			{DepthM: 0, SoundSpeed: 1500},
			{DepthM: coverage, SoundSpeed: 1500},
		},
	}
}
