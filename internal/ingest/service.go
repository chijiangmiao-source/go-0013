package ingest

import (
	"context"
	"sync"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
)

type BusinessKey struct {
	LegID    string
	LineID   string
	Sequence int64
}

type Receipt struct {
	Key         BusinessKey `json:"key"`
	PayloadHash string      `json:"payload_hash"`
	Duplicate   bool        `json:"duplicate"`
	Conflict    bool        `json:"conflict"`
}

type Conflict struct {
	Key          BusinessKey `json:"key"`
	AcceptedHash string      `json:"accepted_hash"`
	ConflictHash string      `json:"conflict_hash"`
}

type Service struct {
	mu        sync.Mutex
	pings     map[BusinessKey]normalize.Ping
	conflicts []Conflict
	late      []normalize.Ping
}

func NewService() *Service {
	return &Service{pings: make(map[BusinessKey]normalize.Ping)}
}

func (s *Service) ReceiveBatch(ctx context.Context, revision domain.LineRevision, raw []domain.PingObservation, cfg domain.SonarConfig) ([]Receipt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if revision.Status == domain.StatusSealed {
		return nil, domain.NewError(domain.CodeSealedImmutable, domain.ClassFatalInput, false, "sealed revision is immutable", nil)
	}
	if revision.Status != domain.StatusReceiving {
		for _, item := range raw {
			p, err := normalize.CanonicalPing(item, cfg)
			if err == nil {
				s.mu.Lock()
				s.late = append(s.late, p)
				s.mu.Unlock()
			}
		}
		return nil, domain.NewError(domain.CodeLineClosed, domain.ClassFatalInput, false, "revision is closed to new pings", nil)
	}
	receipts := make([]Receipt, 0, len(raw))
	for _, item := range raw {
		p, err := normalize.CanonicalPing(item, cfg)
		if err != nil {
			return nil, err
		}
		key := BusinessKey{LegID: p.LegID, LineID: p.LineID, Sequence: p.Sequence}
		s.mu.Lock()
		stored, exists := s.pings[key]
		switch {
		case !exists:
			s.pings[key] = p
			receipts = append(receipts, Receipt{Key: key, PayloadHash: p.PayloadHash})
		case stored.PayloadHash == p.PayloadHash:
			receipts = append(receipts, Receipt{Key: key, PayloadHash: stored.PayloadHash, Duplicate: true})
		default:
			s.conflicts = append(s.conflicts, Conflict{Key: key, AcceptedHash: stored.PayloadHash, ConflictHash: p.PayloadHash})
			receipts = append(receipts, Receipt{Key: key, PayloadHash: stored.PayloadHash, Conflict: true})
		}
		s.mu.Unlock()
	}
	return receipts, nil
}

func (s *Service) PingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pings)
}

func (s *Service) Conflicts(lineID string) []Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Conflict
	for _, conflict := range s.conflicts {
		if conflict.Key.LineID == lineID {
			out = append(out, conflict)
		}
	}
	return out
}

func (s *Service) PingsForLine(lineID string) []normalize.Ping {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]normalize.Ping, 0, len(s.pings))
	for key, ping := range s.pings {
		if key.LineID == lineID {
			out = append(out, ping)
		}
	}
	return out
}
