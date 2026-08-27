package profile

import (
	"sort"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type CandidateExplanation struct {
	ProfileID          string   `json:"profile_id"`
	Version            int      `json:"version"`
	TimeDistanceMS     int64    `json:"time_distance_ms"`
	SpaceDistanceMM    int64    `json:"space_distance_mm"`
	CoverageMarginMM   int64    `json:"coverage_margin_mm"`
	TimeScore          int      `json:"time_score"`
	SpaceScore         int      `json:"space_score"`
	CoverageScore      int      `json:"coverage_score"`
	QualityScore       int      `json:"quality_score"`
	TotalScore         int      `json:"total_score"`
	EliminationReasons []string `json:"elimination_reasons,omitempty"`
}

type Decision struct {
	Code              string                 `json:"code"`
	ConfigVersion     int                    `json:"config_version"`
	RequiredDepthMM   int64                  `json:"required_depth_mm"`
	SelectedProfileID string                 `json:"selected_profile_id,omitempty"`
	SelectedVersion   int                    `json:"selected_version,omitempty"`
	Candidates        []CandidateExplanation `json:"candidates"`
}

func Match(candidates []Profile, cfg MatchConfig, lineStart, lineEnd time.Time, nav []domain.NavPoint, crossesAntimeridian bool, maxEstimatedDepthMM int64) (Decision, error) {
	required := maxEstimatedDepthMM + cfg.DepthMarginMM
	decision := Decision{Code: "MATCHED", ConfigVersion: cfg.Version, RequiredDepthMM: required}
	allDepthOnly := len(candidates) > 0
	var eligible []CandidateExplanation
	for _, p := range candidates {
		ex := explain(p, cfg, lineStart, lineEnd, nav, crossesAntimeridian, required)
		decision.Candidates = append(decision.Candidates, ex)
		if len(ex.EliminationReasons) == 0 {
			eligible = append(eligible, ex)
		}
		if len(ex.EliminationReasons) != 1 || ex.EliminationReasons[0] != "DEPTH_SHORT" {
			allDepthOnly = false
		}
	}
	sortCandidates(decision.Candidates)
	if len(eligible) == 0 {
		if allDepthOnly {
			decision.Code = domain.CodeProfileDepthShort
			return decision, domain.NewError(domain.CodeProfileDepthShort, domain.ClassNeedsData, false, "profile depth coverage is insufficient", map[string]any{"required_depth_mm": required})
		}
		decision.Code = domain.CodeProfileNoCoverage
		return decision, domain.NewError(domain.CodeProfileNoCoverage, domain.ClassNeedsData, false, "no profile satisfies time, space, quality, and depth eligibility", nil)
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].TotalScore == eligible[j].TotalScore {
			if eligible[i].ProfileID == eligible[j].ProfileID {
				return eligible[i].Version < eligible[j].Version
			}
			return eligible[i].ProfileID < eligible[j].ProfileID
		}
		return eligible[i].TotalScore > eligible[j].TotalScore
	})
	if len(eligible) > 1 && eligible[0].TotalScore == eligible[1].TotalScore {
		decision.Code = domain.CodeProfileTie
		return decision, domain.NewError(domain.CodeProfileTie, domain.ClassNeedsData, false, "highest profile score is tied", nil)
	}
	decision.SelectedProfileID = eligible[0].ProfileID
	decision.SelectedVersion = eligible[0].Version
	return decision, nil
}

func explain(p Profile, cfg MatchConfig, lineStart, lineEnd time.Time, nav []domain.NavPoint, crossesAntimeridian bool, requiredDepthMM int64) CandidateExplanation {
	timeDistance := timeDistanceMS(p.CollectedAt, lineStart, lineEnd)
	spaceDistance := int64(0)
	if len(nav) > 0 {
		spaceDistance = domain.ApproxDistanceMM(p.Position, nav[0], crossesAntimeridian)
		for _, point := range nav[1:] {
			if d := domain.ApproxDistanceMM(p.Position, point, crossesAntimeridian); d < spaceDistance {
				spaceDistance = d
			}
		}
	}
	coverageMM := int64(p.CoverageDepthM * 1000)
	coverageMargin := coverageMM - requiredDepthMM
	ex := CandidateExplanation{
		ProfileID:        p.ID,
		Version:          p.Version,
		TimeDistanceMS:   timeDistance,
		SpaceDistanceMM:  spaceDistance,
		CoverageMarginMM: coverageMargin,
		TimeScore:        inverseScore(timeDistance, cfg.MaxTimeDistanceMS),
		SpaceScore:       inverseScore(spaceDistance, cfg.MaxSpaceDistanceMM),
		QualityScore:     qualityScore(p.Quality),
	}
	if coverageMargin > 0 {
		ex.CoverageScore = 10000
	}
	if timeDistance > cfg.MaxTimeDistanceMS {
		ex.EliminationReasons = append(ex.EliminationReasons, "TIME_OUTSIDE")
	}
	if spaceDistance > cfg.MaxSpaceDistanceMM {
		ex.EliminationReasons = append(ex.EliminationReasons, "SPACE_OUTSIDE")
	}
	if !qualityAtLeast(p.Quality, cfg.MinQuality) {
		ex.EliminationReasons = append(ex.EliminationReasons, "QUALITY_LOW")
	}
	if coverageMargin < 0 {
		ex.EliminationReasons = append(ex.EliminationReasons, "DEPTH_SHORT")
	}
	ex.TotalScore = ex.TimeScore*cfg.TimeWeight + ex.SpaceScore*cfg.SpaceWeight + ex.CoverageScore*cfg.CoverageWeight + ex.QualityScore*cfg.QualityWeight
	return ex
}

func timeDistanceMS(collectedAt, start, end time.Time) int64 {
	if !collectedAt.Before(start) && !collectedAt.After(end) {
		return 0
	}
	if collectedAt.Before(start) {
		return start.Sub(collectedAt).Milliseconds()
	}
	return collectedAt.Sub(end).Milliseconds()
}

func sortCandidates(items []CandidateExplanation) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].ProfileID == items[j].ProfileID {
			return items[i].Version < items[j].Version
		}
		return items[i].ProfileID < items[j].ProfileID
	})
}
