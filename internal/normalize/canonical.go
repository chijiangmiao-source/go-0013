package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type Beam struct {
	Index             int   `json:"beam_index"`
	TwoWayMicros      int64 `json:"two_way_micros"`
	AngleMicroradians int64 `json:"angle_microradians"`
	EstimatedDepthMM  int64 `json:"estimated_depth_mm"`
}

type Ping struct {
	LegID            string `json:"leg_id"`
	LineID           string `json:"line_id"`
	Sequence         int64  `json:"ping_sequence"`
	ObservedUnixMS   int64  `json:"observed_unix_ms"`
	LatitudeE7       int64  `json:"latitude_e7"`
	LongitudeE7      int64  `json:"longitude_e7"`
	Beams            []Beam `json:"beams"`
	PayloadHash      string `json:"payload_hash"`
	MaxDepthEstimate int64  `json:"max_depth_estimate_mm"`
}

func CanonicalPing(input domain.PingObservation, cfg domain.SonarConfig) (Ping, error) {
	if input.Sequence <= 0 {
		return Ping{}, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "ping sequence must be positive", nil)
	}
	if input.Navigation.LatitudeDeg < -90 || input.Navigation.LatitudeDeg > 90 {
		return Ping{}, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "latitude outside [-90,90]", nil)
	}
	out := Ping{
		LegID:          input.LegID,
		LineID:         input.LineID,
		Sequence:       input.Sequence,
		ObservedUnixMS: input.ObservedAt.UnixMilli(),
		LatitudeE7:     int64(math.Round(input.Navigation.LatitudeDeg * 1e7)),
		LongitudeE7:    int64(math.Round(domain.NormalizeLongitude(input.Navigation.LongitudeDeg) * 1e7)),
	}
	for _, raw := range input.Beams {
		tt, err := domain.TimeToSeconds(raw.TwoWayTravelTime, raw.TravelTimeUnit)
		if err != nil {
			return Ping{}, err
		}
		angle, err := domain.AngleToRadians(raw.BeamAngle, raw.BeamAngleUnit)
		if err != nil {
			return Ping{}, err
		}
		depth, err := domain.DepthToMeters(raw.EstimatedDepth, raw.EstimatedDepthUnit)
		if err != nil {
			return Ping{}, err
		}
		if tt < cfg.MinTravelTimeSec || tt > cfg.MaxTravelTimeSec {
			return Ping{}, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "travel time outside sonar bounds", nil)
		}
		if math.Abs(angle) >= math.Pi/2 || math.Abs(angle) > cfg.MaxAbsBeamAngleRad {
			return Ping{}, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "beam angle outside sonar bounds", nil)
		}
		if depth < cfg.MinDepthM || depth > cfg.MaxDepthM {
			return Ping{}, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "estimated depth outside sonar bounds", nil)
		}
		depthMM, err := domain.Millimeters(depth)
		if err != nil {
			return Ping{}, err
		}
		if depthMM > out.MaxDepthEstimate {
			out.MaxDepthEstimate = depthMM
		}
		out.Beams = append(out.Beams, Beam{
			Index:             raw.Index,
			TwoWayMicros:      int64(math.Round(tt * 1_000_000)),
			AngleMicroradians: int64(math.Round(angle * 1_000_000)),
			EstimatedDepthMM:  depthMM,
		})
	}
	sort.Slice(out.Beams, func(i, j int) bool { return out.Beams[i].Index < out.Beams[j].Index })
	body, err := json.Marshal(out)
	if err != nil {
		return Ping{}, err
	}
	sum := sha256.Sum256(body)
	out.PayloadHash = hex.EncodeToString(sum[:])
	return out, nil
}

func HashCanonical(v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}
