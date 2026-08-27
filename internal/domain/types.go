package domain

import "time"

type NavPoint struct {
	LatitudeDeg  float64   `json:"latitude_deg"`
	LongitudeDeg float64   `json:"longitude_deg"`
	TimeUTC      time.Time `json:"time_utc,omitempty"`
}

type BeamObservation struct {
	Index              int       `json:"beam_index"`
	TwoWayTravelTime   float64   `json:"two_way_travel_time"`
	TravelTimeUnit     TimeUnit  `json:"travel_time_unit"`
	BeamAngle          float64   `json:"beam_angle"`
	BeamAngleUnit      AngleUnit `json:"beam_angle_unit"`
	EstimatedDepth     float64   `json:"estimated_depth"`
	EstimatedDepthUnit DepthUnit `json:"estimated_depth_unit"`
}

type PingObservation struct {
	LegID       string            `json:"leg_id"`
	LineID      string            `json:"line_id"`
	Sequence    int64             `json:"ping_sequence"`
	ObservedAt  time.Time         `json:"observed_at"`
	Navigation  NavPoint          `json:"navigation"`
	Beams       []BeamObservation `json:"beams"`
	ReceivedAt  time.Time         `json:"received_at,omitempty"`
	RawEnvelope map[string]any    `json:"raw_envelope,omitempty"`
}

type SonarConfig struct {
	ID                 string    `json:"id"`
	Version            int       `json:"version"`
	MaxAbsBeamAngleRad float64   `json:"max_abs_beam_angle_rad"`
	MinTravelTimeSec   float64   `json:"min_travel_time_sec"`
	MaxTravelTimeSec   float64   `json:"max_travel_time_sec"`
	MinDepthM          float64   `json:"min_depth_m"`
	MaxDepthM          float64   `json:"max_depth_m"`
	ContentHash        string    `json:"content_hash,omitempty"`
	CreatedAt          time.Time `json:"created_at,omitempty"`
}

type SurveyLeg struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	EPSG      int       `json:"epsg"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

type SurveyLine struct {
	ID                  string    `json:"id"`
	LegID               string    `json:"leg_id"`
	Start               NavPoint  `json:"start"`
	End                 NavPoint  `json:"end"`
	CrossesAntimeridian bool      `json:"crosses_antimeridian"`
	SonarConfigID       string    `json:"sonar_config_id"`
	SonarConfigVersion  int       `json:"sonar_config_version"`
	AllowedStartUTC     time.Time `json:"allowed_start_utc"`
	AllowedEndUTC       time.Time `json:"allowed_end_utc"`
}

type LineRevision struct {
	ID                 string         `json:"id"`
	LineID             string         `json:"line_id"`
	RevisionNo         int            `json:"revision_no"`
	ParentRevisionID   string         `json:"parent_revision_id,omitempty"`
	Status             RevisionStatus `json:"status"`
	Version            int            `json:"version"`
	FrozenInputHash    string         `json:"frozen_input_hash,omitempty"`
	SelectedProfileID  string         `json:"selected_profile_id,omitempty"`
	SelectedProfileVer int            `json:"selected_profile_version,omitempty"`
	ApprovedResultHash string         `json:"approved_result_hash,omitempty"`
	ApprovedBy         string         `json:"approved_by,omitempty"`
	ApprovalReason     string         `json:"approval_reason,omitempty"`
}

type CorrectedBeam struct {
	PingSequence  int64  `json:"ping_sequence"`
	BeamIndex     int    `json:"beam_index"`
	DepthMM       int64  `json:"depth_mm"`
	AcrossTrackMM int64  `json:"across_track_mm"`
	Flag          string `json:"flag,omitempty"`
}
