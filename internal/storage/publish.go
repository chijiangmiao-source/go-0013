package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/workflow"
)

type ConflictRecord struct {
	LegID        string         `json:"leg_id"`
	LineID       string         `json:"line_id"`
	Sequence     int64          `json:"ping_sequence"`
	AcceptedHash string         `json:"accepted_hash"`
	ConflictHash string         `json:"conflict_hash"`
	RawPayload   string         `json:"raw_payload"`
	Diff         map[string]any `json:"diff"`
	FoundAt      time.Time      `json:"found_at"`
	Disposition  string         `json:"disposition"`
}

func (s *SQLite) CreateJob(ctx context.Context, job workflow.Job) error {
	_, err := s.db.ExecContext(ctx, `insert into correction_jobs(id,revision_id,status,lease_owner,deadline_ms,
		retry_count,max_retries,operation_id,cancel_requested) values(?,?,?,?,?,?,?,?,0)`,
		job.ID, job.RevisionID, string(job.Status), job.LeaseOwner, millis(job.Deadline),
		job.RetryCount, job.MaxRetries, job.OperationID)
	return err
}

func (s *SQLite) HeartbeatJob(ctx context.Context, jobID, owner string, nextDeadline time.Time) error {
	res, err := s.db.ExecContext(ctx, `update correction_jobs set lease_owner=?, deadline_ms=?
		where id=? and status='RUNNING'`, owner, millis(nextDeadline), jobID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return domain.NewError(domain.CodeJobAlreadyFinished, domain.ClassConcurrency, false, "job is not running", nil)
	}
	return nil
}

func (s *SQLite) RequestCancel(ctx context.Context, revisionID string) error {
	_, err := s.db.ExecContext(ctx, `update correction_jobs set cancel_requested=1, status='CANCELED'
		where revision_id=? and status='RUNNING'`, revisionID)
	return err
}

func (s *SQLite) StartAttempt(ctx context.Context, job workflow.Job, ranges [][2]int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer rollback(tx)
	res, err := tx.ExecContext(ctx, `insert into job_attempts(job_id,revision_id,status,started_at_ms)
		values(?,?,?,?)`, job.ID, job.RevisionID, "RUNNING", millis(time.Now().UTC()))
	if err != nil {
		return 0, err
	}
	attemptID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, r := range ranges {
		if _, err := tx.ExecContext(ctx, `insert into job_chunks(attempt_id,ping_start,ping_end,status)
			values(?,?,?,?)`, attemptID, r[0], r[1], "PENDING"); err != nil {
			return 0, err
		}
	}
	return attemptID, tx.Commit()
}

func (s *SQLite) StageCorrections(ctx context.Context, attemptID int64, revisionID string, beams []domain.CorrectedBeam) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	for _, beam := range beams {
		if _, err := tx.ExecContext(ctx, `insert into staged_corrections(attempt_id,revision_id,ping_sequence,beam_index,
			depth_mm,across_track_mm,flag) values(?,?,?,?,?,?,?)
			on conflict(attempt_id,ping_sequence,beam_index) do update set depth_mm=excluded.depth_mm,
			across_track_mm=excluded.across_track_mm, flag=excluded.flag`,
			attemptID, revisionID, beam.PingSequence, beam.BeamIndex, beam.DepthMM, beam.AcrossTrackMM, beam.Flag); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLite) PublishAttempt(ctx context.Context, attemptID int64, revisionID string, expectedVersion int, report correction.Report) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer rollback(tx)
	rev, err := loadRevisionTx(ctx, tx, revisionID)
	if err != nil {
		return "", err
	}
	if rev.Version != expectedVersion {
		return "", domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision version is stale", map[string]any{"current_version": rev.Version})
	}
	job, err := loadJobTx(ctx, tx, revisionID)
	if err != nil {
		return "", err
	}
	if job.Status != workflow.JobRunning {
		return "", domain.NewError(domain.CodeJobAlreadyFinished, domain.ClassConcurrency, false, "job cannot publish results", nil)
	}
	rows, err := tx.QueryContext(ctx, `select ping_sequence,beam_index,depth_mm,across_track_mm,flag
		from staged_corrections where attempt_id=? and revision_id=? order by ping_sequence,beam_index`, attemptID, revisionID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var beams []domain.CorrectedBeam
	for rows.Next() {
		var beam domain.CorrectedBeam
		if err := rows.Scan(&beam.PingSequence, &beam.BeamIndex, &beam.DepthMM, &beam.AcrossTrackMM, &beam.Flag); err != nil {
			return "", err
		}
		beams = append(beams, beam)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	resultHash, err := stableHash(beams)
	if err != nil {
		return "", err
	}
	res, err := tx.ExecContext(ctx, `insert into result_sets(revision_id,result_hash,published_at_ms)
		values(?,?,?)`, revisionID, resultHash, millis(time.Now().UTC()))
	if err != nil {
		return "", err
	}
	resultSetID, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	for _, beam := range beams {
		if _, err := tx.ExecContext(ctx, `insert into corrected_beams(result_set_id,ping_sequence,beam_index,depth_mm,across_track_mm,flag)
			values(?,?,?,?,?,?)`, resultSetID, beam.PingSequence, beam.BeamIndex, beam.DepthMM, beam.AcrossTrackMM, beam.Flag); err != nil {
			return "", err
		}
	}
	violations, err := json.Marshal(report.Violations)
	if err != nil {
		return "", err
	}
	nextStatus := domain.StatusPendingReview
	if !report.Passed {
		nextStatus = domain.StatusQuarantined
	}
	if _, err := tx.ExecContext(ctx, `insert into quality_reports(revision_id,passed,violations_json,created_at_ms)
		values(?,?,?,?) on conflict(revision_id) do update set passed=excluded.passed,
		violations_json=excluded.violations_json, created_at_ms=excluded.created_at_ms`,
		revisionID, boolInt(report.Passed), string(violations), millis(time.Now().UTC())); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `update correction_jobs set status='COMPLETED' where id=?`, job.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `update job_attempts set status='COMPLETED', finished_at_ms=? where id=?`,
		millis(time.Now().UTC()), attemptID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `update line_revisions set status=?, version=version+1 where id=? and version=?`,
		string(nextStatus), revisionID, expectedVersion); err != nil {
		return "", err
	}
	return resultHash, tx.Commit()
}

func (s *SQLite) SaveManifest(ctx context.Context, manifest Manifest) error {
	body, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `insert into sealed_manifests(revision_id,manifest_json,input_hash,result_hash,sha256,created_at_ms)
		values(?,?,?,?,?,?) on conflict(revision_id) do nothing`,
		manifest.RevisionID, string(body), manifest.InputHash, manifest.ResultHash, manifest.SHA256, millis(time.Now().UTC()))
	return err
}

func loadRevisionTx(ctx context.Context, tx *sql.Tx, revisionID string) (domain.LineRevision, error) {
	var rev domain.LineRevision
	var status string
	err := tx.QueryRowContext(ctx, `select id,line_id,revision_no,parent_revision_id,status,version,frozen_input_hash,
		selected_profile_id,selected_profile_version,approved_result_hash,approved_by,approval_reason
		from line_revisions where id=?`, revisionID).Scan(&rev.ID, &rev.LineID, &rev.RevisionNo, &rev.ParentRevisionID,
		&status, &rev.Version, &rev.FrozenInputHash, &rev.SelectedProfileID, &rev.SelectedProfileVer,
		&rev.ApprovedResultHash, &rev.ApprovedBy, &rev.ApprovalReason)
	if err != nil {
		return domain.LineRevision{}, err
	}
	rev.Status = domain.RevisionStatus(status)
	return rev, nil
}

func loadJobTx(ctx context.Context, tx *sql.Tx, revisionID string) (workflow.Job, error) {
	var job workflow.Job
	var status string
	var deadline int64
	err := tx.QueryRowContext(ctx, `select id,revision_id,status,lease_owner,deadline_ms,retry_count,max_retries,operation_id
		from correction_jobs where revision_id=? order by deadline_ms desc limit 1`, revisionID).Scan(&job.ID, &job.RevisionID,
		&status, &job.LeaseOwner, &deadline, &job.RetryCount, &job.MaxRetries, &job.OperationID)
	if err != nil {
		return workflow.Job{}, err
	}
	job.Status = workflow.JobStatus(status)
	job.Deadline = fromMillis(deadline)
	return job, nil
}
