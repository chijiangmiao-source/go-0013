package workflow

import "nearshore-multibeam-correction-archive/internal/domain"

func (e *Engine) ImportRevision(rev domain.LineRevision) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rev.Version == 0 {
		rev.Version = 1
	}
	if rev.Status == "" {
		rev.Status = domain.StatusReceiving
	}
	e.revisions[rev.ID] = rev
}

func (e *Engine) ImportEvents(events []Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events[:0], events...)
}

func (e *Engine) RevisionSnapshot() []domain.LineRevision {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]domain.LineRevision, 0, len(e.revisions))
	for _, rev := range e.revisions {
		out = append(out, rev)
	}
	return out
}

func (e *Engine) ActiveJob(revisionID string) (Job, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job, ok := e.jobs[revisionID]
	return job, ok && job.Status == JobRunning
}
