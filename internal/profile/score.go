package profile

import "math"

type MatchConfig struct {
	Version            int     `json:"version"`
	MaxTimeDistanceMS  int64   `json:"max_time_distance_ms"`
	MaxSpaceDistanceMM int64   `json:"max_space_distance_mm"`
	MinQuality         Quality `json:"min_quality"`
	DepthMarginMM      int64   `json:"depth_margin_mm"`
	TimeWeight         int     `json:"time_weight"`
	SpaceWeight        int     `json:"space_weight"`
	CoverageWeight     int     `json:"coverage_weight"`
	QualityWeight      int     `json:"quality_weight"`
}

func qualityScore(q Quality) int {
	switch q {
	case QualityA:
		return 10000
	case QualityB:
		return 7000
	case QualityC:
		return 4000
	default:
		return 0
	}
}

func qualityAtLeast(q, min Quality) bool {
	return qualityScore(q) >= qualityScore(min)
}

func inverseScore(value, max int64) int {
	if max <= 0 {
		return 0
	}
	if value >= max {
		return 0
	}
	return int(math.Round(float64(max-value) * 10000 / float64(max)))
}
