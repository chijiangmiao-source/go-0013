package workflow

import (
	"sync"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type Event struct {
	RevisionID string                `json:"revision_id"`
	Version    int                   `json:"version"`
	From       domain.RevisionStatus `json:"from"`
	To         domain.RevisionStatus `json:"to"`
	At         time.Time             `json:"at"`
	Reason     string                `json:"reason,omitempty"`
}

type Engine struct {
	mu        sync.Mutex
	revisions map[string]domain.LineRevision
	events    []Event
	jobs      map[string]Job
	now       func() time.Time
}

func NewEngine(now func() time.Time) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{revisions: make(map[string]domain.LineRevision), jobs: make(map[string]Job), now: now}
}

func (e *Engine) CreateRevision(rev domain.LineRevision) domain.LineRevision {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rev.Status == "" {
		rev.Status = domain.StatusReceiving
	}
	if rev.Version == 0 {
		rev.Version = 1
	}
	e.revisions[rev.ID] = rev
	e.events = append(e.events, Event{RevisionID: rev.ID, Version: rev.Version, To: rev.Status, At: e.now(), Reason: "created"})
	return rev
}

func (e *Engine) Get(revisionID string) (domain.LineRevision, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	return rev, ok
}

func (e *Engine) Transition(revisionID string, expectedVersion int, to domain.RevisionStatus, reason string) (domain.LineRevision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok {
		return domain.LineRevision{}, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision does not exist", nil)
	}
	if rev.Version != expectedVersion {
		return rev, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", map[string]any{"current_version": rev.Version})
	}
	active := e.jobs[revisionID].Status == JobRunning
	if !domain.CanTransition(rev.Status, to, rev.ApprovedResultHash != "", active) {
		return rev, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "revision state transition is not allowed", map[string]any{"from": rev.Status, "to": to})
	}
	from := rev.Status
	rev.Status = to
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: to, At: e.now(), Reason: reason})
	return rev, nil
}

func (e *Engine) Events(revisionID string) []Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Event
	for _, event := range e.events {
		if event.RevisionID == revisionID {
			out = append(out, event)
		}
	}
	return out
}
