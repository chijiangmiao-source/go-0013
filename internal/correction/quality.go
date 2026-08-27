package correction

import (
	"math"
	"sort"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type RuleConfig struct {
	MaxCenterDepthDeltaMM int64
	MaxInvalidRatio       float64
	MinCoverageRatio      float64
	MaxJumpRatio          float64
}

type Violation struct {
	RuleCode     string `json:"rule_code"`
	PingSequence int64  `json:"ping_sequence"`
	BeamIndex    int    `json:"beam_index"`
}

type Report struct {
	Passed     bool        `json:"passed"`
	Violations []Violation `json:"violations"`
}

func Evaluate(beams []domain.CorrectedBeam, cfg RuleConfig) Report {
	report := Report{Passed: true}
	if len(beams) == 0 {
		return Report{Passed: false, Violations: []Violation{{RuleCode: "Q_NO_RESULTS"}}}
	}
	sort.Slice(beams, func(i, j int) bool {
		if beams[i].PingSequence == beams[j].PingSequence {
			return beams[i].BeamIndex < beams[j].BeamIndex
		}
		return beams[i].PingSequence < beams[j].PingSequence
	})
	invalid := 0
	for i, beam := range beams {
		if beam.Flag == "INVALID" || beam.DepthMM <= 0 {
			invalid++
			report.Violations = append(report.Violations, Violation{RuleCode: "Q_INVALID_BEAM", PingSequence: beam.PingSequence, BeamIndex: beam.BeamIndex})
		}
		if i > 0 && beams[i-1].PingSequence == beam.PingSequence && math.Abs(float64(beam.DepthMM-beams[i-1].DepthMM)) > float64(cfg.MaxCenterDepthDeltaMM) {
			report.Violations = append(report.Violations, Violation{RuleCode: "Q_BEAM_JUMP", PingSequence: beam.PingSequence, BeamIndex: beam.BeamIndex})
		}
	}
	if float64(invalid)/float64(len(beams)) > cfg.MaxInvalidRatio {
		report.Violations = append(report.Violations, Violation{RuleCode: "Q_INVALID_RATIO"})
	}
	sort.Slice(report.Violations, func(i, j int) bool {
		if report.Violations[i].RuleCode == report.Violations[j].RuleCode {
			if report.Violations[i].PingSequence == report.Violations[j].PingSequence {
				return report.Violations[i].BeamIndex < report.Violations[j].BeamIndex
			}
			return report.Violations[i].PingSequence < report.Violations[j].PingSequence
		}
		return report.Violations[i].RuleCode < report.Violations[j].RuleCode
	})
	report.Passed = len(report.Violations) == 0
	return report
}
