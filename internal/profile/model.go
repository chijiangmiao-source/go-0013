package profile

import (
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type Quality string

const (
	QualityA Quality = "A"
	QualityB Quality = "B"
	QualityC Quality = "C"
)

type Sample struct {
	DepthM     float64 `json:"depth_m"`
	SoundSpeed float64 `json:"sound_speed_mps"`
}

type Profile struct {
	ID             string          `json:"profile_id"`
	Version        int             `json:"version"`
	Position       domain.NavPoint `json:"position"`
	CollectedAt    time.Time       `json:"collected_at"`
	ValidFrom      time.Time       `json:"valid_from"`
	ValidUntil     time.Time       `json:"valid_until"`
	Quality        Quality         `json:"quality"`
	CoverageDepthM float64         `json:"coverage_depth_m"`
	Samples        []Sample        `json:"samples"`
	ContentHash    string          `json:"content_hash"`
	Source         string          `json:"source,omitempty"`
	CreatedAt      time.Time       `json:"created_at,omitempty"`
}

type Repository interface {
	Create(Profile) (Profile, error)
	ListEligible() ([]Profile, error)
}
