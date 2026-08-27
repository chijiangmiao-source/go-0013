package profile

import (
	"math"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
)

type ValidationConfig struct {
	MaxSampleGapM float64
	MinSpeedMPS   float64
	MaxSpeedMPS   float64
}

func Validate(p Profile, cfg ValidationConfig) (Profile, error) {
	if p.ID == "" || p.Version <= 0 {
		return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "profile id and version are required", nil)
	}
	if p.ValidUntil.Before(p.ValidFrom) {
		return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "valid window is inverted", nil)
	}
	if p.Quality != QualityA && p.Quality != QualityB && p.Quality != QualityC {
		return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "profile quality must be A, B, or C", nil)
	}
	if len(p.Samples) < 2 {
		return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "at least two samples are required", nil)
	}
	prevDepth := -1.0
	for _, sample := range p.Samples {
		if !domain.IsFinite(sample.DepthM) || !domain.IsFinite(sample.SoundSpeed) || sample.DepthM < 0 {
			return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "profile sample values must be finite", nil)
		}
		if sample.DepthM <= prevDepth {
			return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "profile sample depths must strictly increase", nil)
		}
		if prevDepth >= 0 && cfg.MaxSampleGapM > 0 && sample.DepthM-prevDepth > cfg.MaxSampleGapM {
			return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "profile sample depth gap is too large", nil)
		}
		if sample.SoundSpeed < cfg.MinSpeedMPS || sample.SoundSpeed > cfg.MaxSpeedMPS {
			return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "sound speed outside configured range", nil)
		}
		prevDepth = sample.DepthM
	}
	if math.Abs(prevDepth-p.CoverageDepthM) > 0.001 {
		return Profile{}, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "declared coverage must match deepest sample", nil)
	}
	hash, err := normalize.HashCanonical(p.Samples)
	if err != nil {
		return Profile{}, err
	}
	p.ContentHash = hash
	return p, nil
}
