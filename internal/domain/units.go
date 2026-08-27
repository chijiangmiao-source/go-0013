package domain

import (
	"math"
)

type TimeUnit string
type AngleUnit string
type DepthUnit string
type SpeedUnit string

const (
	TimeSeconds      TimeUnit  = "s"
	TimeMicroseconds TimeUnit  = "us"
	AngleDegrees     AngleUnit = "deg"
	AngleRadians     AngleUnit = "rad"
	DepthMeters      DepthUnit = "m"
	DepthCentimeters DepthUnit = "cm"
	SpeedMetersSec   SpeedUnit = "mps"
)

func TimeToSeconds(v float64, unit TimeUnit) (float64, error) {
	if !IsFinite(v) || v <= 0 {
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "travel time must be positive and finite", nil)
	}
	switch unit {
	case TimeSeconds:
		return v, nil
	case TimeMicroseconds:
		return v / 1_000_000, nil
	default:
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "unsupported travel time unit", map[string]any{"unit": unit})
	}
}

func AngleToRadians(v float64, unit AngleUnit) (float64, error) {
	if !IsFinite(v) {
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "beam angle must be finite", nil)
	}
	switch unit {
	case AngleRadians:
		return v, nil
	case AngleDegrees:
		return v * math.Pi / 180, nil
	default:
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "unsupported angle unit", map[string]any{"unit": unit})
	}
}

func DepthToMeters(v float64, unit DepthUnit) (float64, error) {
	if !IsFinite(v) || v < 0 {
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "depth must be non-negative and finite", nil)
	}
	switch unit {
	case DepthMeters:
		return v, nil
	case DepthCentimeters:
		return v / 100, nil
	default:
		return 0, NewError(CodeInvalidObservation, ClassFatalInput, false, "unsupported depth unit", map[string]any{"unit": unit})
	}
}

func Millimeters(v float64) (int64, error) {
	if !IsFinite(v) {
		return 0, NewError(CodeInvalidCorrection, ClassFatalInput, false, "non-finite millimeter value", nil)
	}
	return int64(math.Round(v * 1000)), nil
}

func IsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
