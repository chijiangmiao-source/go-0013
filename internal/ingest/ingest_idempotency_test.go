package ingest_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/ingest"
)

func TestConcurrentDuplicatePingIsAcceptedOnce(t *testing.T) {
	svc := ingest.NewService()
	rev := domain.LineRevision{ID: "rev-1", LineID: "line-1", Status: domain.StatusReceiving, Version: 1}
	ping := makePing(1, time.Unix(10, 0), 20, 5)
	hashes := make(chan string, 32)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			receipts, err := svc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{ping}, sonarConfig())
			if err != nil {
				t.Errorf("ReceiveBatch returned error: %v", err)
				return
			}
			hashes <- receipts[0].PayloadHash
		}()
	}
	wg.Wait()
	close(hashes)
	var first string
	for hash := range hashes {
		if first == "" {
			first = hash
		}
		if hash != first {
			t.Fatalf("duplicate receipt hash changed: %s != %s", hash, first)
		}
	}
	if got := svc.PingCount(); got != 1 {
		t.Fatalf("expected one stored ping, got %d", got)
	}
}

func TestConflictingPingPreservesAcceptedRecord(t *testing.T) {
	svc := ingest.NewService()
	rev := domain.LineRevision{ID: "rev-1", LineID: "line-1", Status: domain.StatusReceiving, Version: 1}
	if _, err := svc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{makePing(1, time.Unix(10, 0), 20, 5)}, sonarConfig()); err != nil {
		t.Fatal(err)
	}
	receipts, err := svc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{makePing(1, time.Unix(10, 0), 21, 5)}, sonarConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !receipts[0].Conflict {
		t.Fatal("expected conflict receipt")
	}
	if got := svc.PingCount(); got != 1 {
		t.Fatalf("conflict overwrote accepted record, count=%d", got)
	}
	if conflicts := svc.Conflicts("line-1"); len(conflicts) != 1 || conflicts[0].AcceptedHash == conflicts[0].ConflictHash {
		t.Fatalf("expected one conflict with distinct hashes, got %#v", conflicts)
	}
}

func TestFreezeInputSortsAndRejectsGapsAndClockRollback(t *testing.T) {
	rev := domain.LineRevision{ID: "rev-1", LineID: "line-1", Status: domain.StatusReceiving, Version: 1}
	svc := ingest.NewService()
	if _, err := svc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{
		makePing(2, time.Unix(20, 0), 20, 5),
		makePing(1, time.Unix(10, 0), 20, 5),
	}, sonarConfig()); err != nil {
		t.Fatal(err)
	}
	hash, pings, err := svc.FreezeInput("line-1", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" || len(pings) != 2 || pings[0].Sequence != 1 {
		t.Fatalf("unexpected frozen input: hash=%q pings=%#v", hash, pings)
	}

	gapSvc := ingest.NewService()
	if _, err := gapSvc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{
		makePing(1, time.Unix(10, 0), 20, 5),
		makePing(3, time.Unix(30, 0), 20, 5),
	}, sonarConfig()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gapSvc.FreezeInput("line-1", time.Second); domain.ErrorCode(err) != domain.CodeDataIncomplete {
		t.Fatalf("expected E_DATA_INCOMPLETE, got %v", err)
	}

	rollbackSvc := ingest.NewService()
	if _, err := rollbackSvc.ReceiveBatch(context.Background(), rev, []domain.PingObservation{
		makePing(1, time.Unix(20, 0), 20, 5),
		makePing(2, time.Unix(10, 0), 20, 5),
	}, sonarConfig()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := rollbackSvc.FreezeInput("line-1", time.Second); domain.ErrorCode(err) != domain.CodeClockRollback {
		t.Fatalf("expected E_CLOCK_ROLLBACK, got %v", err)
	}
}

func sonarConfig() domain.SonarConfig {
	return domain.SonarConfig{
		ID:                 "sonar-1",
		Version:            1,
		MaxAbsBeamAngleRad: 1.5,
		MinTravelTimeSec:   0.001,
		MaxTravelTimeSec:   2,
		MinDepthM:          0,
		MaxDepthM:          400,
	}
}

func makePing(seq int64, observed time.Time, depth float64, angle float64) domain.PingObservation {
	return domain.PingObservation{
		LegID:      "leg-1",
		LineID:     "line-1",
		Sequence:   seq,
		ObservedAt: observed,
		Navigation: domain.NavPoint{LatitudeDeg: 31, LongitudeDeg: 122, TimeUTC: observed},
		Beams: []domain.BeamObservation{{
			Index:              1,
			TwoWayTravelTime:   0.1,
			TravelTimeUnit:     domain.TimeSeconds,
			BeamAngle:          angle,
			BeamAngleUnit:      domain.AngleDegrees,
			EstimatedDepth:     depth,
			EstimatedDepthUnit: domain.DepthMeters,
		}},
	}
}
