package workflow_test

import (
	"sync"
	"testing"
	"time"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/workflow"
)

func TestLegalStateSequenceAndIllegalTransition(t *testing.T) {
	engine := workflow.NewEngine(func() time.Time { return time.Unix(100, 0) })
	engine.CreateRevision(domain.LineRevision{ID: "rev-1", LineID: "line-1"})
	rev, err := engine.Transition("rev-1", 1, domain.StatusAwaitingProfile, "submit")
	if err != nil {
		t.Fatal(err)
	}
	if rev.Version != 2 || rev.Status != domain.StatusAwaitingProfile {
		t.Fatalf("unexpected revision after submit: %#v", rev)
	}
	if _, err := engine.Transition("rev-1", 2, domain.StatusSealed, "seal"); domain.ErrorCode(err) != domain.CodeStateTransition {
		t.Fatalf("expected invalid transition, got %v", err)
	}
	if events := engine.Events("rev-1"); len(events) != 2 || events[1].Version != 2 {
		t.Fatalf("unexpected events: %#v", events)
	}
}

func TestConcurrentStartCreatesOneActiveJob(t *testing.T) {
	engine := workflow.NewEngine(time.Now)
	engine.CreateRevision(domain.LineRevision{ID: "rev-1", LineID: "line-1", Status: domain.StatusAwaitingProfile, Version: 1})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := engine.StartCorrection("rev-1", 1, "op")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	success := 0
	for err := range errs {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("expected one successful start, got %d", success)
	}
	if _, err := engine.StartCorrection("rev-1", 1, "late"); domain.ErrorCode(err) != domain.CodeVersionStale {
		t.Fatalf("expected stale version for old start, got %v", err)
	}
}

func TestCancelAndCompleteConflictBoundaries(t *testing.T) {
	engine := workflow.NewEngine(time.Now)
	engine.CreateRevision(domain.LineRevision{ID: "cancel-first", LineID: "line-1", Status: domain.StatusAwaitingProfile, Version: 1})
	if _, err := engine.StartCorrection("cancel-first", 1, "start"); err != nil {
		t.Fatal(err)
	}
	if err := engine.Cancel("cancel-first", 2); err != nil {
		t.Fatal(err)
	}
	if err := engine.Complete("cancel-first", 3, true); domain.ErrorCode(err) != domain.CodeJobAlreadyFinished {
		t.Fatalf("expected late complete rejection, got %v", err)
	}

	engine.CreateRevision(domain.LineRevision{ID: "complete-first", LineID: "line-2", Status: domain.StatusAwaitingProfile, Version: 1})
	if _, err := engine.StartCorrection("complete-first", 1, "start"); err != nil {
		t.Fatal(err)
	}
	if err := engine.Complete("complete-first", 2, true); err != nil {
		t.Fatal(err)
	}
	if err := engine.Cancel("complete-first", 3); domain.ErrorCode(err) != domain.CodeJobAlreadyFinished {
		t.Fatalf("expected cancel rejection after complete, got %v", err)
	}
}

func TestQualityGateSortsHardRuleViolations(t *testing.T) {
	report := correction.Evaluate([]domain.CorrectedBeam{
		{PingSequence: 2, BeamIndex: 2, DepthMM: -1, Flag: "INVALID"},
		{PingSequence: 1, BeamIndex: 1, DepthMM: 1000},
		{PingSequence: 1, BeamIndex: 2, DepthMM: 10_000},
	}, correction.RuleConfig{MaxCenterDepthDeltaMM: 1000, MaxInvalidRatio: 0.2})
	if report.Passed || len(report.Violations) < 2 {
		t.Fatalf("expected failed quality report, got %#v", report)
	}
	if report.Violations[0].RuleCode > report.Violations[1].RuleCode {
		t.Fatalf("violations are not stably sorted: %#v", report.Violations)
	}
}
