package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
)

type Manifest struct {
	RevisionID       string                 `json:"revision_id"`
	AlgorithmVersion string                 `json:"algorithm_version"`
	InputHash        string                 `json:"input_hash"`
	ResultHash       string                 `json:"result_hash"`
	QualitySummary   map[string]int         `json:"quality_summary"`
	Beams            []domain.CorrectedBeam `json:"beams"`
	SHA256           string                 `json:"sha256"`
}

func BuildManifest(revision domain.LineRevision, beams []domain.CorrectedBeam, inputHash string, quality map[string]int) (Manifest, error) {
	sorted := append([]domain.CorrectedBeam(nil), beams...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].PingSequence == sorted[j].PingSequence {
			return sorted[i].BeamIndex < sorted[j].BeamIndex
		}
		return sorted[i].PingSequence < sorted[j].PingSequence
	})
	resultHash, err := hash(sorted)
	if err != nil {
		return Manifest{}, err
	}
	manifest := Manifest{
		RevisionID:       revision.ID,
		AlgorithmVersion: correction.AlgorithmVersion,
		InputHash:        inputHash,
		ResultHash:       resultHash,
		QualitySummary:   quality,
		Beams:            sorted,
	}
	bodyHash, err := hash(manifest)
	if err != nil {
		return Manifest{}, err
	}
	manifest.SHA256 = bodyHash
	return manifest, nil
}

func hash(v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}
