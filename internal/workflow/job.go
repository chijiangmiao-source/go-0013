package workflow

import (
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type JobStatus string

const (
	JobRunning   JobStatus = "RUNNING"
	JobCanceled  JobStatus = "CANCELED"
	JobCompleted JobStatus = "COMPLETED"
)

type Job struct {
	ID          string    `json:"id"`
	RevisionID  string    `json:"revision_id"`
	Status      JobStatus `json:"status"`
	LeaseOwner  string    `json:"lease_owner"`
	Deadline    time.Time `json:"deadline"`
	RetryCount  int       `json:"retry_count"`
	MaxRetries  int       `json:"max_retries"`
	OperationID string    `json:"operation_id"`
}

func (e *Engine) StartCorrection(revisionID string, expectedVersion int, operationID string) (Job, error) {
	return e.StartCorrectionWithProfile(revisionID, expectedVersion, operationID, "", 0)
}

func (e *Engine) StartCorrectionWithProfile(revisionID string, expectedVersion int, operationID string, profileID string, profileVersion int) (Job, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return Job{}, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	if rev.Status != domain.StatusAwaitingProfile {
		return Job{}, domain.NewError(domain.CodeStateTransition, domain.ClassFatalInput, false, "revision must await profile before correction starts", nil)
	}
	if job := e.jobs[revisionID]; job.Status == JobRunning {
		return Job{}, domain.NewError(domain.CodeJobAlreadyActive, domain.ClassConcurrency, false, "active correction job already exists", nil)
	}
	job := Job{ID: revisionID + "-job", RevisionID: revisionID, Status: JobRunning, Deadline: e.now().Add(time.Minute), OperationID: operationID, MaxRetries: 3}
	e.jobs[revisionID] = job
	from := rev.Status
	rev.Status = domain.StatusCorrecting
	rev.SelectedProfileID = profileID
	rev.SelectedProfileVer = profileVersion
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: "start_correction"})
	return job, nil
}

func (e *Engine) Cancel(revisionID string, expectedVersion int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	job := e.jobs[revisionID]
	if job.Status == JobCompleted {
		return domain.NewError(domain.CodeJobAlreadyFinished, domain.ClassConcurrency, false, "correction job already finished", nil)
	}
	if job.Status == JobRunning {
		job.Status = JobCanceled
		e.jobs[revisionID] = job
	}
	from := rev.Status
	rev.Status = domain.StatusAwaitingProfile
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: "cancel"})
	return nil
}

func (e *Engine) Complete(revisionID string, expectedVersion int, qualityPassed bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	rev, ok := e.revisions[revisionID]
	if !ok || rev.Version != expectedVersion {
		return domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", nil)
	}
	job := e.jobs[revisionID]
	if job.Status == JobCanceled {
		return domain.NewError(domain.CodeJobAlreadyFinished, domain.ClassConcurrency, false, "correction job is no longer publishable", nil)
	}
	job.Status = JobCompleted
	e.jobs[revisionID] = job
	from := rev.Status
	if qualityPassed {
		rev.Status = domain.StatusPendingReview
	} else {
		rev.Status = domain.StatusQuarantined
	}
	rev.Version++
	e.revisions[revisionID] = rev
	e.events = append(e.events, Event{RevisionID: revisionID, Version: rev.Version, From: from, To: rev.Status, At: e.now(), Reason: "complete"})
	return nil
}
