package storage

import (
	"sync"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/profile"
)

type Memory struct {
	mu        sync.Mutex
	Legs      map[string]domain.SurveyLeg
	Lines     map[string]domain.SurveyLine
	Profiles  map[string]profile.Profile
	Results   map[string][]domain.CorrectedBeam
	Manifests map[string]Manifest
}

func NewMemory() *Memory {
	return &Memory{
		Legs:      make(map[string]domain.SurveyLeg),
		Lines:     make(map[string]domain.SurveyLine),
		Profiles:  make(map[string]profile.Profile),
		Results:   make(map[string][]domain.CorrectedBeam),
		Manifests: make(map[string]Manifest),
	}
}

func (m *Memory) PutLeg(leg domain.SurveyLeg) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Legs[leg.ID] = leg
}

func (m *Memory) PutLine(line domain.SurveyLine) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Lines[line.ID] = line
}

func (m *Memory) PutResults(revisionID string, beams []domain.CorrectedBeam) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Results[revisionID] = append([]domain.CorrectedBeam(nil), beams...)
}

func (m *Memory) ResultsFor(revisionID string) []domain.CorrectedBeam {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.CorrectedBeam(nil), m.Results[revisionID]...)
}
