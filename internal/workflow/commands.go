package workflow

import (
	"nearshore-multibeam-correction-archive/internal/domain"
)

func (e *Engine) Submit(revisionID string, expectedVersion int, frozenInputHash string) (domain.LineRevision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return rev, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	if !domain.CanTransition(rev.Status, domain.StatusAwaitingProfile, false, false) {
		return rev, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "revision cannot be submitted", map[string]any{"from": rev.Status})
	}
	from := rev.Status
	rev.Status = domain.StatusAwaitingProfile
	rev.FrozenInputHash = frozenInputHash
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: "submit"})
	return rev, nil
}

func (e *Engine) Review(revisionID string, expectedVersion int, approve bool, reviewer, reason, resultHash string) (domain.LineRevision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return rev, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	if rev.Status != domain.StatusPendingReview {
		return rev, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "revision is not pending review", nil)
	}
	from := rev.Status
	reasonCode := "review_approved"
	if approve {
		rev.ApprovedBy = reviewer
		rev.ApprovalReason = reason
		rev.ApprovedResultHash = resultHash
	} else {
		rev.Status = domain.StatusQuarantined
		reasonCode = "review_rejected"
	}
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: reasonCode})
	return rev, nil
}

func (e *Engine) Seal(revisionID string, expectedVersion int, resultHash string) (domain.LineRevision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return rev, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	if rev.Status != domain.StatusPendingReview || rev.ApprovedResultHash == "" {
		return rev, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "revision must be approved before sealing", nil)
	}
	if rev.ApprovedResultHash != resultHash {
		return rev, domain.NewError(domain.CodeManifestHashMismatch, domain.ClassConcurrency, false, "approved result hash is no longer current", nil)
	}
	from := rev.Status
	rev.Status = domain.StatusSealed
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: "seal"})
	return rev, nil
}

func (e *Engine) CreateSuccessor(parentID, successorID string, expectedVersion int) (domain.LineRevision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	parent, ok := e.revisions[parentID]
	if !ok || parent.Version != expectedVersion {
		return domain.LineRevision{}, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "parent revision version is stale", nil)
	}
	if parent.Status != domain.StatusSealed && parent.Status != domain.StatusPendingReview && parent.Status != domain.StatusQuarantined {
		return domain.LineRevision{}, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "successor requires a stable parent revision", nil)
	}
	child := domain.LineRevision{
		ID:               successorID,
		LineID:           parent.LineID,
		RevisionNo:       parent.RevisionNo + 1,
		ParentRevisionID: parent.ID,
		Status:           domain.StatusAwaitingProfile,
		Version:          1,
		FrozenInputHash:  parent.FrozenInputHash,
	}
	e.revisions[child.ID] = child
	e.events = append(e.events, Event{RevisionID: child.ID, Version: child.Version, To: child.Status, At: e.now(), Reason: "successor"})
	return child, nil
}
