package storage

var schemaStatements = []string{
	`pragma journal_mode = wal`,
	`pragma foreign_keys = on`,
	`create table if not exists survey_legs(
		id text primary key,
		name text not null,
		epsg integer not null,
		starts_at integer not null,
		ends_at integer not null,
		version integer not null,
		created_at integer not null
	)`,
	`create table if not exists sonar_configs(
		id text not null,
		version integer not null,
		max_abs_beam_angle_rad real not null,
		min_travel_time_sec real not null,
		max_travel_time_sec real not null,
		min_depth_m real not null,
		max_depth_m real not null,
		content_hash text not null,
		created_at integer not null,
		primary key(id, version)
	)`,
	`create table if not exists survey_lines(
		id text primary key,
		leg_id text not null,
		start_json text not null,
		end_json text not null,
		crosses_antimeridian integer not null,
		sonar_config_id text not null,
		sonar_config_version integer not null,
		allowed_start_utc integer not null,
		allowed_end_utc integer not null,
		line_json text not null
	)`,
	`create table if not exists line_revisions(
		id text primary key,
		line_id text not null,
		revision_no integer not null,
		parent_revision_id text not null default '',
		status text not null,
		version integer not null,
		frozen_input_hash text not null default '',
		selected_profile_id text not null default '',
		selected_profile_version integer not null default 0,
		approved_result_hash text not null default '',
		approved_by text not null default '',
		approval_reason text not null default ''
	)`,
	`create table if not exists ingress_items(
		id integer primary key autoincrement,
		leg_id text not null,
		line_id text not null,
		ping_sequence integer not null,
		payload_hash text not null,
		raw_json text not null,
		normalized_json text not null,
		confirmed integer not null,
		created_at_ms integer not null
	)`,
	`create table if not exists pings(
		leg_id text not null,
		line_id text not null,
		ping_sequence integer not null,
		observed_ms integer not null,
		latitude_deg real not null,
		longitude_deg real not null,
		payload_hash text not null,
		primary key(leg_id,line_id,ping_sequence)
	)`,
	`create table if not exists beams(
		leg_id text not null,
		line_id text not null,
		ping_sequence integer not null,
		beam_index integer not null,
		two_way_travel_time_sec real not null,
		beam_angle_rad real not null,
		estimated_depth_m real not null,
		primary key(leg_id,line_id,ping_sequence,beam_index)
	)`,
	`create table if not exists ingress_conflicts(
		id integer primary key autoincrement,
		leg_id text not null,
		line_id text not null,
		ping_sequence integer not null,
		accepted_hash text not null,
		conflict_hash text not null,
		raw_payload text not null,
		diff_json text not null,
		found_at_ms integer not null,
		disposition text not null
	)`,
	`create table if not exists sound_speed_profiles(
		id text not null,
		version integer not null,
		latitude_deg real not null,
		longitude_deg real not null,
		collected_at_ms integer not null,
		valid_from_ms integer not null,
		valid_until_ms integer not null,
		quality text not null,
		coverage_depth_m real not null,
		content_hash text not null,
		source text not null,
		primary key(id,version)
	)`,
	`create table if not exists profile_samples(
		profile_id text not null,
		profile_version integer not null,
		ordinal integer not null,
		depth_m real not null,
		sound_speed_mps real not null,
		primary key(profile_id,profile_version,ordinal)
	)`,
	`create table if not exists match_decisions(
		revision_id text not null,
		config_version integer not null,
		required_depth_mm integer not null,
		selected_profile_id text not null,
		selected_profile_version integer not null,
		decision_code text not null,
		decision_hash text not null,
		created_at_ms integer not null,
		primary key(revision_id,config_version)
	)`,
	`create table if not exists match_candidates(
		revision_id text not null,
		config_version integer not null,
		profile_id text not null,
		profile_version integer not null,
		time_distance_ms integer not null,
		space_distance_mm integer not null,
		coverage_margin_mm integer not null,
		time_score integer not null,
		space_score integer not null,
		coverage_score integer not null,
		quality_score integer not null,
		total_score integer not null,
		elimination_reasons text not null,
		primary key(revision_id,config_version,profile_id,profile_version)
	)`,
	`create table if not exists correction_jobs(
		id text primary key,
		revision_id text not null,
		status text not null,
		lease_owner text not null,
		deadline_ms integer not null,
		retry_count integer not null,
		max_retries integer not null,
		operation_id text not null,
		cancel_requested integer not null default 0
	)`,
	`create unique index if not exists correction_jobs_one_active
		on correction_jobs(revision_id) where status='RUNNING'`,
	`create table if not exists job_attempts(
		id integer primary key autoincrement,
		job_id text not null,
		revision_id text not null,
		status text not null,
		started_at_ms integer not null,
		finished_at_ms integer not null default 0,
		failure_code text not null default ''
	)`,
	`create table if not exists job_chunks(
		id integer primary key autoincrement,
		attempt_id integer not null,
		ping_start integer not null,
		ping_end integer not null,
		status text not null,
		failure_injection text not null default ''
	)`,
	`create table if not exists staged_corrections(
		attempt_id integer not null,
		revision_id text not null,
		ping_sequence integer not null,
		beam_index integer not null,
		depth_mm integer not null,
		across_track_mm integer not null,
		flag text not null,
		primary key(attempt_id,ping_sequence,beam_index)
	)`,
	`create table if not exists result_sets(
		id integer primary key autoincrement,
		revision_id text not null,
		result_hash text not null,
		published_at_ms integer not null
	)`,
	`create table if not exists corrected_beams(
		result_set_id integer not null,
		ping_sequence integer not null,
		beam_index integer not null,
		depth_mm integer not null,
		across_track_mm integer not null,
		flag text not null,
		primary key(result_set_id,ping_sequence,beam_index)
	)`,
	`create table if not exists quality_reports(
		revision_id text primary key,
		passed integer not null,
		violations_json text not null,
		created_at_ms integer not null
	)`,
	`create table if not exists state_events(
		revision_id text not null,
		version integer not null,
		from_status text not null,
		to_status text not null,
		at_ms integer not null,
		reason text not null,
		primary key(revision_id,version,reason)
	)`,
	`create table if not exists sealed_manifests(
		revision_id text primary key,
		manifest_json text not null,
		input_hash text not null,
		result_hash text not null,
		sha256 text not null,
		created_at_ms integer not null
	)`,
}
