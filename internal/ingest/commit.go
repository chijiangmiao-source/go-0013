package ingest

import (
	"sort"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
)

func (s *Service) FreezeInput(lineID string, clockTolerance time.Duration) (string, []normalize.Ping, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pings []normalize.Ping
	for key, ping := range s.pings {
		if key.LineID == lineID {
			pings = append(pings, ping)
		}
	}
	sort.Slice(pings, func(i, j int) bool { return pings[i].Sequence < pings[j].Sequence })
	for i := 1; i < len(pings); i++ {
		if pings[i].Sequence != pings[i-1].Sequence+1 {
			return "", nil, domain.NewError(domain.CodeDataIncomplete, domain.ClassNeedsData, false, "ping sequence gap", map[string]any{
				"after":    pings[i-1].Sequence,
				"expected": pings[i-1].Sequence + 1,
				"got":      pings[i].Sequence,
			})
		}
		prev := time.UnixMilli(pings[i-1].ObservedUnixMS)
		next := time.UnixMilli(pings[i].ObservedUnixMS)
		if next.Add(clockTolerance).Before(prev) {
			return "", nil, domain.NewError(domain.CodeClockRollback, domain.ClassFatalInput, false, "device clock rolled back by ping sequence", map[string]any{
				"previous_sequence": pings[i-1].Sequence,
				"sequence":          pings[i].Sequence,
			})
		}
	}
	hash, err := normalize.HashCanonical(pings)
	if err != nil {
		return "", nil, err
	}
	return hash, pings, nil
}
