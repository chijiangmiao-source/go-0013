package correction

import (
	"math"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/profile"
)

const AlgorithmVersion = "layered-ray-mm-v1"

type Result struct {
	DepthMM       int64  `json:"depth_mm"`
	AcrossTrackMM int64  `json:"across_track_mm"`
	Algorithm     string `json:"algorithm"`
}

func CorrectBeam(samples []profile.Sample, beam domain.BeamObservation) (Result, error) {
	if len(samples) < 2 {
		return Result{}, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, "at least two sound speed samples are required", nil)
	}
	twoWay, err := domain.TimeToSeconds(beam.TwoWayTravelTime, beam.TravelTimeUnit)
	if err != nil {
		return Result{}, err
	}
	angle, err := domain.AngleToRadians(beam.BeamAngle, beam.BeamAngleUnit)
	if err != nil {
		return Result{}, err
	}
	if math.Abs(angle) >= math.Pi/2 || !domain.IsFinite(angle) {
		return Result{}, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, "singular or non-finite beam angle", nil)
	}
	remaining := twoWay / 2
	p := math.Sin(angle) / samples[0].SoundSpeed
	var depth, across float64
	for i := 0; remaining > 0 && i < len(samples); i++ {
		speed := samples[i].SoundSpeed
		if i+1 < len(samples) {
			speed = (samples[i].SoundSpeed + samples[i+1].SoundSpeed) / 2
		}
		sinTheta := p * speed
		if math.Abs(sinTheta) >= 1 || !domain.IsFinite(sinTheta) {
			return Result{}, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, "total internal reflection or non-finite ray", nil)
		}
		cosTheta := math.Sqrt(1 - sinTheta*sinTheta)
		if cosTheta <= 0 || !domain.IsFinite(cosTheta) {
			return Result{}, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, "invalid layer traversal", nil)
		}
		layerThickness := math.Inf(1)
		if i+1 < len(samples) {
			layerThickness = samples[i+1].DepthM - samples[i].DepthM
		}
		timeToBoundary := layerThickness / (speed * cosTheta)
		stepTime := remaining
		if stepTime > timeToBoundary {
			stepTime = timeToBoundary
		}
		stepDepth := stepTime * speed * cosTheta
		depth += stepDepth
		across += math.Abs(stepDepth * sinTheta / cosTheta)
		remaining -= stepTime
	}
	depthMM, err := domain.Millimeters(depth)
	if err != nil {
		return Result{}, err
	}
	acrossMM, err := domain.Millimeters(across)
	if err != nil {
		return Result{}, err
	}
	return Result{DepthMM: depthMM, AcrossTrackMM: acrossMM, Algorithm: AlgorithmVersion}, nil
}
