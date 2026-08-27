package correction_test

import (
	"math"
	"testing"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/profile"
)

func TestLayeredRayCorrectionQuantizesToMillimeters(t *testing.T) {
	got, err := correction.CorrectBeam(samples(), beam(0.2, domain.TimeSeconds, 0, domain.AngleDegrees))
	if err != nil {
		t.Fatal(err)
	}
	if got.DepthMM != 150_000 || got.AcrossTrackMM != 0 || got.Algorithm != correction.AlgorithmVersion {
		t.Fatalf("unexpected correction result: %#v", got)
	}
}

func TestUnitConversionsProduceSameCorrection(t *testing.T) {
	seconds, err := correction.CorrectBeam(samples(), beam(0.2, domain.TimeSeconds, 10, domain.AngleDegrees))
	if err != nil {
		t.Fatal(err)
	}
	radians, err := correction.CorrectBeam(samples(), beam(200_000, domain.TimeMicroseconds, 10*math.Pi/180, domain.AngleRadians))
	if err != nil {
		t.Fatal(err)
	}
	if seconds != radians {
		t.Fatalf("unit conversion changed correction: %#v != %#v", seconds, radians)
	}
}

func TestAntimeridianUsesShortestLongitudeDifference(t *testing.T) {
	a := domain.NavPoint{LatitudeDeg: 0, LongitudeDeg: 179.9}
	b := domain.NavPoint{LatitudeDeg: 0, LongitudeDeg: -179.9}
	if got := domain.ShortestDeltaLongitude(a.LongitudeDeg, b.LongitudeDeg); math.Abs(got-0.2) > 0.000001 {
		t.Fatalf("unexpected shortest longitude delta: %f", got)
	}
	if dist := domain.ApproxDistanceMM(a, b, true); dist > 25_000_000 {
		t.Fatalf("antimeridian distance used long path: %d", dist)
	}
}

func TestExtremeLegalAngleAndSingularAngleBoundaries(t *testing.T) {
	if _, err := correction.CorrectBeam(samples(), beam(0.2, domain.TimeSeconds, 89, domain.AngleDegrees)); err != nil {
		t.Fatalf("extreme legal angle failed: %v", err)
	}
	if _, err := correction.CorrectBeam(samples(), beam(0.2, domain.TimeSeconds, 90, domain.AngleDegrees)); domain.ErrorCode(err) != domain.CodeInvalidCorrection {
		t.Fatalf("expected invalid correction for singular angle, got %v", err)
	}
	if _, err := correction.CorrectBeam(samples(), beam(0.2, domain.TimeSeconds, math.Inf(1), domain.AngleRadians)); domain.ErrorCode(err) != domain.CodeInvalidObservation {
		t.Fatalf("expected invalid observation for non-finite angle, got %v", err)
	}
}

func samples() []profile.Sample {
	return []profile.Sample{{DepthM: 0, SoundSpeed: 1500}, {DepthM: 300, SoundSpeed: 1500}}
}

func beam(tt float64, ttUnit domain.TimeUnit, angle float64, angleUnit domain.AngleUnit) domain.BeamObservation {
	return domain.BeamObservation{
		Index:              1,
		TwoWayTravelTime:   tt,
		TravelTimeUnit:     ttUnit,
		BeamAngle:          angle,
		BeamAngleUnit:      angleUnit,
		EstimatedDepth:     100,
		EstimatedDepthUnit: domain.DepthMeters,
	}
}
