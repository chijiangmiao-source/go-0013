package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	_ "modernc.org/sqlite"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
	"nearshore-multibeam-correction-archive/internal/profile"
	"nearshore-multibeam-correction-archive/internal/workflow"
)

type SQLite struct {
	db *sql.DB
}

type RecoveryPlan struct {
	PendingIngress []IngressRecord `json:"pending_ingress"`
	ExpiredJobs    []workflow.Job  `json:"expired_jobs"`
	OpenAttempts   []AttemptRecord `json:"open_attempts"`
}

type IngressRecord struct {
	ID          int64     `json:"id"`
	LegID       string    `json:"leg_id"`
	LineID      string    `json:"line_id"`
	Sequence    int64     `json:"ping_sequence"`
	PayloadHash string    `json:"payload_hash"`
	Confirmed   bool      `json:"confirmed"`
	CreatedAt   time.Time `json:"created_at"`
}

type AttemptRecord struct {
	ID         int64     `json:"id"`
	JobID      string    `json:"job_id"`
	RevisionID string    `json:"revision_id"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
}

func OpenSQLite(path string) (*SQLite, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &SQLite{db: db}
	if err := store.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLite) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *SQLite) Migrate(ctx context.Context) error {
	for _, stmt := range schemaStatements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLite) SaveLeg(ctx context.Context, leg domain.SurveyLeg) error {
	if leg.CreatedAt.IsZero() {
		leg.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `insert into survey_legs(id,name,epsg,starts_at,ends_at,version,created_at)
		values(?,?,?,?,?,?,?)
		on conflict(id) do update set name=excluded.name, epsg=excluded.epsg, starts_at=excluded.starts_at,
		ends_at=excluded.ends_at, version=excluded.version`,
		leg.ID, leg.Name, leg.EPSG, millis(leg.StartsAt), millis(leg.EndsAt), leg.Version, millis(leg.CreatedAt))
	return err
}

func (s *SQLite) SaveSonarConfig(ctx context.Context, cfg domain.SonarConfig) error {
	if cfg.CreatedAt.IsZero() {
		cfg.CreatedAt = time.Now().UTC()
	}
	if cfg.ContentHash == "" {
		sum, err := stableHash(cfg)
		if err != nil {
			return err
		}
		cfg.ContentHash = sum
	}
	_, err := s.db.ExecContext(ctx, `insert into sonar_configs(id,version,max_abs_beam_angle_rad,min_travel_time_sec,
		max_travel_time_sec,min_depth_m,max_depth_m,content_hash,created_at)
		values(?,?,?,?,?,?,?,?,?)
		on conflict(id,version) do nothing`,
		cfg.ID, cfg.Version, cfg.MaxAbsBeamAngleRad, cfg.MinTravelTimeSec, cfg.MaxTravelTimeSec,
		cfg.MinDepthM, cfg.MaxDepthM, cfg.ContentHash, millis(cfg.CreatedAt))
	return err
}

func (s *SQLite) SaveLine(ctx context.Context, line domain.SurveyLine) error {
	body, err := json.Marshal(line)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `insert into survey_lines(id,leg_id,start_json,end_json,crosses_antimeridian,
		sonar_config_id,sonar_config_version,allowed_start_utc,allowed_end_utc,line_json)
		values(?,?,?,?,?,?,?,?,?,?)
		on conflict(id) do update set leg_id=excluded.leg_id, start_json=excluded.start_json, end_json=excluded.end_json,
		crosses_antimeridian=excluded.crosses_antimeridian, sonar_config_id=excluded.sonar_config_id,
		sonar_config_version=excluded.sonar_config_version, allowed_start_utc=excluded.allowed_start_utc,
		allowed_end_utc=excluded.allowed_end_utc, line_json=excluded.line_json`,
		line.ID, line.LegID, mustJSON(line.Start), mustJSON(line.End), boolInt(line.CrossesAntimeridian),
		line.SonarConfigID, line.SonarConfigVersion, millis(line.AllowedStartUTC), millis(line.AllowedEndUTC), string(body))
	return err
}

func (s *SQLite) SaveRevision(ctx context.Context, rev domain.LineRevision) error {
	_, err := s.db.ExecContext(ctx, `insert into line_revisions(id,line_id,revision_no,parent_revision_id,status,version,
		frozen_input_hash,selected_profile_id,selected_profile_version,approved_result_hash,approved_by,approval_reason)
		values(?,?,?,?,?,?,?,?,?,?,?,?)
		on conflict(id) do update set status=excluded.status, version=excluded.version, frozen_input_hash=excluded.frozen_input_hash,
		selected_profile_id=excluded.selected_profile_id, selected_profile_version=excluded.selected_profile_version,
		approved_result_hash=excluded.approved_result_hash, approved_by=excluded.approved_by, approval_reason=excluded.approval_reason`,
		rev.ID, rev.LineID, rev.RevisionNo, rev.ParentRevisionID, string(rev.Status), rev.Version, rev.FrozenInputHash,
		rev.SelectedProfileID, rev.SelectedProfileVer, rev.ApprovedResultHash, rev.ApprovedBy, rev.ApprovalReason)
	return err
}

func (s *SQLite) SaveEvent(ctx context.Context, event workflow.Event) error {
	_, err := s.db.ExecContext(ctx, `insert into state_events(revision_id,version,from_status,to_status,at_ms,reason)
		values(?,?,?,?,?,?)
		on conflict(revision_id,version,reason) do nothing`,
		event.RevisionID, event.Version, string(event.From), string(event.To), millis(event.At), event.Reason)
	return err
}

func (s *SQLite) SavePing(ctx context.Context, ping normalize.Ping, raw any, confirmed bool) error {
	body, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	pingBody, err := json.Marshal(ping)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	if _, err := tx.ExecContext(ctx, `insert into ingress_items(leg_id,line_id,ping_sequence,payload_hash,raw_json,
		normalized_json,confirmed,created_at_ms) values(?,?,?,?,?,?,?,?)`,
		ping.LegID, ping.LineID, ping.Sequence, ping.PayloadHash, string(body), string(pingBody), boolInt(confirmed), millis(time.Now().UTC())); err != nil {
		return err
	}
	if confirmed {
		if err := insertCanonicalPing(ctx, tx, ping); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLite) SaveConflict(ctx context.Context, conflict ConflictRecord) error {
	body, err := json.Marshal(conflict.Diff)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `insert into ingress_conflicts(leg_id,line_id,ping_sequence,accepted_hash,
		conflict_hash,raw_payload,diff_json,found_at_ms,disposition)
		values(?,?,?,?,?,?,?,?,?)`,
		conflict.LegID, conflict.LineID, conflict.Sequence, conflict.AcceptedHash, conflict.ConflictHash,
		conflict.RawPayload, string(body), millis(conflict.FoundAt), conflict.Disposition)
	return err
}

func (s *SQLite) SaveProfile(ctx context.Context, p profile.Profile) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	if _, err := tx.ExecContext(ctx, `insert into sound_speed_profiles(id,version,latitude_deg,longitude_deg,collected_at_ms,
		valid_from_ms,valid_until_ms,quality,coverage_depth_m,content_hash,source)
		values(?,?,?,?,?,?,?,?,?,?,?) on conflict(id,version) do nothing`,
		p.ID, p.Version, p.Position.LatitudeDeg, p.Position.LongitudeDeg, millis(p.CollectedAt),
		millis(p.ValidFrom), millis(p.ValidUntil), string(p.Quality), p.CoverageDepthM, p.ContentHash, p.Source); err != nil {
		return err
	}
	for i, sample := range p.Samples {
		if _, err := tx.ExecContext(ctx, `insert into profile_samples(profile_id,profile_version,ordinal,depth_m,sound_speed_mps)
			values(?,?,?,?,?) on conflict(profile_id,profile_version,ordinal) do update set depth_m=excluded.depth_m,
			sound_speed_mps=excluded.sound_speed_mps`, p.ID, p.Version, i, sample.DepthM, sample.SoundSpeed); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLite) SaveMatchDecision(ctx context.Context, revisionID string, decision profile.Decision) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	decisionHash, err := stableHash(decision)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `insert into match_decisions(revision_id,config_version,required_depth_mm,
		selected_profile_id,selected_profile_version,decision_code,decision_hash,created_at_ms)
		values(?,?,?,?,?,?,?,?)
		on conflict(revision_id,config_version) do update set selected_profile_id=excluded.selected_profile_id,
		selected_profile_version=excluded.selected_profile_version,decision_code=excluded.decision_code,decision_hash=excluded.decision_hash`,
		revisionID, decision.ConfigVersion, decision.RequiredDepthMM, decision.SelectedProfileID, decision.SelectedVersion,
		decision.Code, decisionHash, millis(time.Now().UTC())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `delete from match_candidates where revision_id=? and config_version=?`, revisionID, decision.ConfigVersion); err != nil {
		return err
	}
	for _, candidate := range decision.Candidates {
		reasons, err := json.Marshal(candidate.EliminationReasons)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `insert into match_candidates(revision_id,config_version,profile_id,profile_version,
			time_distance_ms,space_distance_mm,coverage_margin_mm,time_score,space_score,coverage_score,quality_score,total_score,
			elimination_reasons) values(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			revisionID, decision.ConfigVersion, candidate.ProfileID, candidate.Version, candidate.TimeDistanceMS,
			candidate.SpaceDistanceMM, candidate.CoverageMarginMM, candidate.TimeScore, candidate.SpaceScore,
			candidate.CoverageScore, candidate.QualityScore, candidate.TotalScore, string(reasons)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertCanonicalPing(ctx context.Context, tx *sql.Tx, ping normalize.Ping) error {
	if _, err := tx.ExecContext(ctx, `insert into pings(leg_id,line_id,ping_sequence,observed_ms,latitude_deg,longitude_deg,payload_hash)
		values(?,?,?,?,?,?,?) on conflict(leg_id,line_id,ping_sequence) do nothing`,
		ping.LegID, ping.LineID, ping.Sequence, ping.ObservedUnixMS, float64(ping.LatitudeE7)/1e7, float64(ping.LongitudeE7)/1e7, ping.PayloadHash); err != nil {
		return err
	}
	for _, beam := range ping.Beams {
		if _, err := tx.ExecContext(ctx, `insert into beams(leg_id,line_id,ping_sequence,beam_index,two_way_travel_time_sec,
			beam_angle_rad,estimated_depth_m)
			values(?,?,?,?,?,?,?) on conflict(leg_id,line_id,ping_sequence,beam_index) do nothing`,
			ping.LegID, ping.LineID, ping.Sequence, beam.Index, float64(beam.TwoWayMicros)/1_000_000, float64(beam.AngleMicroradians)/1_000_000, float64(beam.EstimatedDepthMM)/1000); err != nil {
			return err
		}
	}
	return nil
}

func rollback(tx *sql.Tx) {
	if tx != nil {
		_ = tx.Rollback()
	}
}

func mustJSON(v any) string {
	body, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(body)
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UTC().UnixMilli()
}

func fromMillis(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v).UTC()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func sqlNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
