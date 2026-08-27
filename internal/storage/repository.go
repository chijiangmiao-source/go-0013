package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"time"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/profile"
	"nearshore-multibeam-correction-archive/internal/workflow"
)

func (s *SQLite) LoadRevisions(ctx context.Context) ([]domain.LineRevision, error) {
	rows, err := s.db.QueryContext(ctx, `select id,line_id,revision_no,parent_revision_id,status,version,frozen_input_hash,
		selected_profile_id,selected_profile_version,approved_result_hash,approved_by,approval_reason
		from line_revisions order by line_id,revision_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.LineRevision
	for rows.Next() {
		var rev domain.LineRevision
		var status string
		if err := rows.Scan(&rev.ID, &rev.LineID, &rev.RevisionNo, &rev.ParentRevisionID, &status, &rev.Version,
			&rev.FrozenInputHash, &rev.SelectedProfileID, &rev.SelectedProfileVer, &rev.ApprovedResultHash,
			&rev.ApprovedBy, &rev.ApprovalReason); err != nil {
			return nil, err
		}
		rev.Status = domain.RevisionStatus(status)
		out = append(out, rev)
	}
	return out, rows.Err()
}

func (s *SQLite) LoadEvents(ctx context.Context) ([]workflow.Event, error) {
	rows, err := s.db.QueryContext(ctx, `select revision_id,version,from_status,to_status,at_ms,reason
		from state_events order by revision_id,version,at_ms`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []workflow.Event
	for rows.Next() {
		var event workflow.Event
		var from, to string
		var at int64
		if err := rows.Scan(&event.RevisionID, &event.Version, &from, &to, &at, &event.Reason); err != nil {
			return nil, err
		}
		event.From = domain.RevisionStatus(from)
		event.To = domain.RevisionStatus(to)
		event.At = fromMillis(at)
		out = append(out, event)
	}
	return out, rows.Err()
}

func (s *SQLite) LoadProfiles(ctx context.Context) ([]profile.Profile, error) {
	rows, err := s.db.QueryContext(ctx, `select id,version,latitude_deg,longitude_deg,collected_at_ms,valid_from_ms,
		valid_until_ms,quality,coverage_depth_m,content_hash,source from sound_speed_profiles order by id,version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var profiles []profile.Profile
	for rows.Next() {
		var p profile.Profile
		var quality string
		var collected, validFrom, validUntil int64
		if err := rows.Scan(&p.ID, &p.Version, &p.Position.LatitudeDeg, &p.Position.LongitudeDeg, &collected,
			&validFrom, &validUntil, &quality, &p.CoverageDepthM, &p.ContentHash, &p.Source); err != nil {
			return nil, err
		}
		p.CollectedAt = fromMillis(collected)
		p.ValidFrom = fromMillis(validFrom)
		p.ValidUntil = fromMillis(validUntil)
		p.Quality = profile.Quality(quality)
		samples, err := s.loadSamples(ctx, p.ID, p.Version)
		if err != nil {
			return nil, err
		}
		p.Samples = samples
		profiles = append(profiles, p)
	}
	return profiles, rows.Err()
}

func (s *SQLite) loadSamples(ctx context.Context, profileID string, version int) ([]profile.Sample, error) {
	rows, err := s.db.QueryContext(ctx, `select depth_m,sound_speed_mps from profile_samples
		where profile_id=? and profile_version=? order by ordinal`, profileID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []profile.Sample
	for rows.Next() {
		var sample profile.Sample
		if err := rows.Scan(&sample.DepthM, &sample.SoundSpeed); err != nil {
			return nil, err
		}
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}

func (s *SQLite) LoadResults(ctx context.Context, revisionID string) ([]domain.CorrectedBeam, error) {
	var setID int64
	err := s.db.QueryRowContext(ctx, `select id from result_sets where revision_id=? order by id desc limit 1`, revisionID).Scan(&setID)
	if sqlNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `select ping_sequence,beam_index,depth_mm,across_track_mm,flag
		from corrected_beams where result_set_id=? order by ping_sequence,beam_index`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var beams []domain.CorrectedBeam
	for rows.Next() {
		var beam domain.CorrectedBeam
		if err := rows.Scan(&beam.PingSequence, &beam.BeamIndex, &beam.DepthMM, &beam.AcrossTrackMM, &beam.Flag); err != nil {
			return nil, err
		}
		beams = append(beams, beam)
	}
	return beams, rows.Err()
}

func (s *SQLite) LoadManifest(ctx context.Context, revisionID string) (Manifest, bool, error) {
	var body string
	err := s.db.QueryRowContext(ctx, `select manifest_json from sealed_manifests where revision_id=?`, revisionID).Scan(&body)
	if sqlNoRows(err) {
		return Manifest{}, false, nil
	}
	if err != nil {
		return Manifest{}, false, err
	}
	var manifest Manifest
	if err := json.Unmarshal([]byte(body), &manifest); err != nil {
		return Manifest{}, false, err
	}
	return manifest, true, nil
}

func (s *SQLite) LoadQualityReport(ctx context.Context, revisionID string) (correction.Report, bool, error) {
	var passed int
	var body string
	err := s.db.QueryRowContext(ctx, `select passed,violations_json from quality_reports where revision_id=?`, revisionID).Scan(&passed, &body)
	if sqlNoRows(err) {
		return correction.Report{}, false, nil
	}
	if err != nil {
		return correction.Report{}, false, err
	}
	var violations []correction.Violation
	if err := json.Unmarshal([]byte(body), &violations); err != nil {
		return correction.Report{}, false, err
	}
	return correction.Report{Passed: passed == 1, Violations: violations}, true, nil
}

func (s *SQLite) Recover(ctx context.Context, now time.Time, maxRetries int) (RecoveryPlan, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RecoveryPlan{}, err
	}
	defer rollback(tx)
	pending, err := loadPendingIngressTx(ctx, tx)
	if err != nil {
		return RecoveryPlan{}, err
	}
	expired, err := loadExpiredJobsTx(ctx, tx, now)
	if err != nil {
		return RecoveryPlan{}, err
	}
	openAttempts, err := loadOpenAttemptsTx(ctx, tx)
	if err != nil {
		return RecoveryPlan{}, err
	}
	for _, job := range expired {
		if job.RetryCount+1 > maxRetries {
			if _, err := tx.ExecContext(ctx, `update correction_jobs set status='FAILED', retry_count=retry_count+1 where id=?`, job.ID); err != nil {
				return RecoveryPlan{}, err
			}
			if _, err := tx.ExecContext(ctx, `update line_revisions set status=?, version=version+1 where id=?`,
				string(domain.StatusQuarantined), job.RevisionID); err != nil {
				return RecoveryPlan{}, err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `update correction_jobs set retry_count=retry_count+1, deadline_ms=? where id=?`,
			millis(now.Add(time.Minute)), job.ID); err != nil {
			return RecoveryPlan{}, err
		}
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].LineID == pending[j].LineID {
			return pending[i].Sequence < pending[j].Sequence
		}
		return pending[i].LineID < pending[j].LineID
	})
	return RecoveryPlan{PendingIngress: pending, ExpiredJobs: expired, OpenAttempts: openAttempts}, tx.Commit()
}

func loadPendingIngressTx(ctx context.Context, tx *sql.Tx) ([]IngressRecord, error) {
	rows, err := tx.QueryContext(ctx, `select id,leg_id,line_id,ping_sequence,payload_hash,confirmed,created_at_ms
		from ingress_items where confirmed=0 order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IngressRecord
	for rows.Next() {
		var item IngressRecord
		var confirmed int
		var created int64
		if err := rows.Scan(&item.ID, &item.LegID, &item.LineID, &item.Sequence, &item.PayloadHash, &confirmed, &created); err != nil {
			return nil, err
		}
		item.Confirmed = confirmed == 1
		item.CreatedAt = fromMillis(created)
		out = append(out, item)
	}
	return out, rows.Err()
}

func loadExpiredJobsTx(ctx context.Context, tx *sql.Tx, now time.Time) ([]workflow.Job, error) {
	rows, err := tx.QueryContext(ctx, `select id,revision_id,status,lease_owner,deadline_ms,retry_count,max_retries,operation_id
		from correction_jobs where status='RUNNING' and deadline_ms < ? order by revision_id,id`, millis(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []workflow.Job
	for rows.Next() {
		var job workflow.Job
		var status string
		var deadline int64
		if err := rows.Scan(&job.ID, &job.RevisionID, &status, &job.LeaseOwner, &deadline,
			&job.RetryCount, &job.MaxRetries, &job.OperationID); err != nil {
			return nil, err
		}
		job.Status = workflow.JobStatus(status)
		job.Deadline = fromMillis(deadline)
		out = append(out, job)
	}
	return out, rows.Err()
}

func loadOpenAttemptsTx(ctx context.Context, tx *sql.Tx) ([]AttemptRecord, error) {
	rows, err := tx.QueryContext(ctx, `select id,job_id,revision_id,status,started_at_ms from job_attempts
		where status='RUNNING' order by revision_id,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AttemptRecord
	for rows.Next() {
		var attempt AttemptRecord
		var started int64
		if err := rows.Scan(&attempt.ID, &attempt.JobID, &attempt.RevisionID, &attempt.Status, &started); err != nil {
			return nil, err
		}
		attempt.StartedAt = fromMillis(started)
		out = append(out, attempt)
	}
	return out, rows.Err()
}
