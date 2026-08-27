package storage_test

import (
	"testing"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/storage"
)

func TestManifestSortAndHashAreStable(t *testing.T) {
	rev := domain.LineRevision{ID: "rev-1", LineID: "line-1", Status: domain.StatusSealed, Version: 5}
	beams := []domain.CorrectedBeam{
		{PingSequence: 2, BeamIndex: 1, DepthMM: 2000, AcrossTrackMM: 100},
		{PingSequence: 1, BeamIndex: 2, DepthMM: 1200, AcrossTrackMM: 50},
		{PingSequence: 1, BeamIndex: 1, DepthMM: 1100, AcrossTrackMM: 40},
	}
	first, err := storage.BuildManifest(rev, beams, "input", map[string]int{"passed": 1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := storage.BuildManifest(rev, beams, "input", map[string]int{"passed": 1})
	if err != nil {
		t.Fatal(err)
	}
	if first.SHA256 == "" || first.SHA256 != second.SHA256 || first.Beams[0].BeamIndex != 1 {
		t.Fatalf("manifest is not stable: %#v %#v", first, second)
	}
}

func TestMemoryRepositoryPublishesOnlyVisibleResultSets(t *testing.T) {
	store := storage.NewMemory()
	store.PutResults("rev-1", []domain.CorrectedBeam{{PingSequence: 1, BeamIndex: 1, DepthMM: 1000}})
	if got := store.ResultsFor("rev-1"); len(got) != 1 {
		t.Fatalf("expected visible result set, got %#v", got)
	}
	if got := store.ResultsFor("rev-2"); len(got) != 0 {
		t.Fatalf("unexpected partial result visibility: %#v", got)
	}
}

func TestFakeClockAdvancesLeaseDeadlinesDeterministically(t *testing.T) {
	start := time.Unix(1000, 0)
	clock := storage.NewFakeClock(start)
	clock.Advance(3 * time.Minute)
	if got := clock.Now(); !got.Equal(start.Add(3 * time.Minute)) {
		t.Fatalf("fake clock did not advance deterministically: %s", got)
	}
}
