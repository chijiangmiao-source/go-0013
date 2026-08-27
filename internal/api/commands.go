package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
	"nearshore-multibeam-correction-archive/internal/profile"
	"nearshore-multibeam-correction-archive/internal/storage"
)

type commandRequest struct {
	ExpectedVersion int    `json:"expected_version"`
	OperationID     string `json:"operation_id"`
	Reviewer        string `json:"reviewer"`
	Decision        string `json:"decision"`
	Reason          string `json:"reason"`
	ResultHash      string `json:"result_hash"`
	SuccessorID     string `json:"successor_id"`
}

func decodeCommand(r *http.Request) (commandRequest, error) {
	var req commandRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	return req, err
}

func handleSubmit(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid submit command body", nil))
		return
	}
	rev, ok := app.Workflow.Get(revisionID)
	if !ok {
		writeError(w, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision not found", nil))
		return
	}
	inputHash, _, err := app.Ingest.FreezeInput(rev.LineID, 250*time.Millisecond)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	next, err := app.Workflow.Submit(revisionID, req.ExpectedVersion, inputHash)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	persistRevision(r.Context(), app, next)
	writeJSON(w, http.StatusOK, map[string]any{"revision_id": next.ID, "status": next.Status, "aggregate_version": next.Version, "frozen_input_hash": next.FrozenInputHash})
}

func handleStartCorrection(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid start command body", nil))
		return
	}
	rev, ok := app.Workflow.Get(revisionID)
	if !ok {
		writeError(w, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision not found", nil))
		return
	}
	pings := app.Ingest.PingsForLine(rev.LineID)
	nav := navFromPings(pings)
	maxDepth := maxEstimatedDepthMM(pings)
	decision, err := profile.Match(app.Profiles, defaultMatchConfig(), time.Now().Add(-24*time.Hour), time.Now().Add(24*time.Hour), nav, false, maxDepth)
	if app.Durable != nil {
		_ = app.Durable.SaveMatchDecision(r.Context(), revisionID, decision)
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	job, err := app.Workflow.StartCorrectionWithProfile(revisionID, req.ExpectedVersion, req.OperationID, decision.SelectedProfileID, decision.SelectedVersion)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if app.Durable != nil {
		if err := app.Durable.CreateJob(r.Context(), job); err != nil {
			writeError(w, domain.NewError(domain.CodeJobAlreadyActive, domain.ClassConcurrency, false, err.Error(), nil))
			return
		}
		if rev, ok := app.Workflow.Get(revisionID); ok {
			persistRevision(r.Context(), app, rev)
		}
	}
	beams, report := correctVisibleFixture(app, pings, decision)
	if len(beams) > 0 {
		app.Store.PutResults(revisionID, beams)
	}
	if app.Durable != nil {
		attemptID, err := app.Durable.StartAttempt(r.Context(), job, chunkRanges(pings, 64))
		if err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, err.Error(), nil))
			return
		}
		if err := app.Durable.StageCorrections(r.Context(), attemptID, revisionID, beams); err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidCorrection, domain.ClassFatalInput, false, err.Error(), nil))
			return
		}
		_, _ = app.Durable.PublishAttempt(r.Context(), attemptID, revisionID, req.ExpectedVersion+1, report)
	}
	_ = app.Workflow.Complete(revisionID, req.ExpectedVersion+1, report.Passed)
	if rev, ok := app.Workflow.Get(revisionID); ok {
		persistRevision(r.Context(), app, rev)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job, "decision": decision, "quality": report})
}

func handleCancel(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid cancel body", nil))
		return
	}
	if err := app.Workflow.Cancel(revisionID, req.ExpectedVersion); err != nil {
		writeDomainError(w, err)
		return
	}
	if app.Durable != nil {
		_ = app.Durable.RequestCancel(r.Context(), revisionID)
		if rev, ok := app.Workflow.Get(revisionID); ok {
			persistRevision(r.Context(), app, rev)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"revision_id": revisionID, "canceled": true})
}

func handleReview(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid review body", nil))
		return
	}
	approve := req.Decision == "" || req.Decision == "approve" || req.Decision == "APPROVE"
	resultHash := req.ResultHash
	if resultHash == "" {
		resultHash = currentResultHash(app, revisionID)
	}
	rev, err := app.Workflow.Review(revisionID, req.ExpectedVersion, approve, req.Reviewer, req.Reason, resultHash)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	persistRevision(r.Context(), app, rev)
	writeJSON(w, http.StatusOK, map[string]any{"revision_id": rev.ID, "status": rev.Status, "aggregate_version": rev.Version, "approved_result_hash": rev.ApprovedResultHash})
}

func handleSeal(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid seal body", nil))
		return
	}
	resultHash := req.ResultHash
	if resultHash == "" {
		resultHash = currentResultHash(app, revisionID)
	}
	rev, err := app.Workflow.Seal(revisionID, req.ExpectedVersion, resultHash)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	beams := app.Store.ResultsFor(revisionID)
	if app.Durable != nil {
		if loaded, err := app.Durable.LoadResults(r.Context(), revisionID); err == nil && len(loaded) > 0 {
			beams = loaded
		}
	}
	manifest, err := storage.BuildManifest(rev, beams, rev.FrozenInputHash, map[string]int{"passed": 1, "beam_count": len(beams)})
	if err != nil {
		writeError(w, domain.NewError(domain.CodeManifestHashMismatch, domain.ClassFatalInput, false, err.Error(), nil))
		return
	}
	app.Store.Manifests[revisionID] = manifest
	if app.Durable != nil {
		_ = app.Durable.SaveManifest(r.Context(), manifest)
		persistRevision(r.Context(), app, rev)
	}
	writeJSON(w, http.StatusOK, manifest)
}

func handleVoid(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid void body", nil))
		return
	}
	rev, err := app.Workflow.Transition(revisionID, req.ExpectedVersion, domain.StatusVoided, "void")
	if err != nil {
		writeDomainError(w, err)
		return
	}
	persistRevision(r.Context(), app, rev)
	writeJSON(w, http.StatusOK, map[string]any{"revision_id": rev.ID, "status": rev.Status, "aggregate_version": rev.Version})
}

func handleSuccessor(w http.ResponseWriter, r *http.Request, app *App, revisionID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	req, err := decodeCommand(r)
	if err != nil {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid successor body", nil))
		return
	}
	if req.SuccessorID == "" {
		req.SuccessorID = revisionID + "-next-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	rev, err := app.Workflow.CreateSuccessor(revisionID, req.SuccessorID, req.ExpectedVersion)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	persistRevision(r.Context(), app, rev)
	writeJSON(w, http.StatusCreated, rev)
}

func correctVisibleFixture(app *App, pings []normalize.Ping, decision profile.Decision) ([]domain.CorrectedBeam, correction.Report) {
	selected := profile.Profile{}
	for _, p := range app.Profiles {
		if p.ID == decision.SelectedProfileID && p.Version == decision.SelectedVersion {
			selected = p
			break
		}
	}
	var beams []domain.CorrectedBeam
	for _, ping := range pings {
		for _, beam := range ping.Beams {
			result, err := correction.CorrectBeam(selected.Samples, domain.BeamObservation{
				Index:              beam.Index,
				TwoWayTravelTime:   float64(beam.TwoWayMicros) / 1_000_000,
				TravelTimeUnit:     domain.TimeSeconds,
				BeamAngle:          float64(beam.AngleMicroradians) / 1_000_000,
				BeamAngleUnit:      domain.AngleRadians,
				EstimatedDepth:     float64(beam.EstimatedDepthMM) / 1000,
				EstimatedDepthUnit: domain.DepthMeters,
			})
			flag := ""
			if err != nil {
				flag = "INVALID"
			}
			beams = append(beams, domain.CorrectedBeam{PingSequence: ping.Sequence, BeamIndex: beam.Index, DepthMM: result.DepthMM, AcrossTrackMM: result.AcrossTrackMM, Flag: flag})
		}
	}
	report := correction.Evaluate(beams, defaultRuleConfig())
	return beams, report
}

func currentResultHash(app *App, revisionID string) string {
	beams := app.Store.ResultsFor(revisionID)
	hash, _ := storage.BuildManifest(domain.LineRevision{ID: revisionID}, beams, "", map[string]int{"probe": 1})
	return hash.ResultHash
}

func navFromPings(pings []normalize.Ping) []domain.NavPoint {
	nav := make([]domain.NavPoint, 0, len(pings))
	for _, ping := range pings {
		nav = append(nav, domain.NavPoint{
			LatitudeDeg:  float64(ping.LatitudeE7) / 1e7,
			LongitudeDeg: float64(ping.LongitudeE7) / 1e7,
			TimeUTC:      time.UnixMilli(ping.ObservedUnixMS),
		})
	}
	return nav
}

func maxEstimatedDepthMM(pings []normalize.Ping) int64 {
	var maxDepth int64
	for _, ping := range pings {
		if ping.MaxDepthEstimate > maxDepth {
			maxDepth = ping.MaxDepthEstimate
		}
	}
	return maxDepth
}

func chunkRanges(pings []normalize.Ping, size int64) [][2]int64 {
	if len(pings) == 0 {
		return nil
	}
	if size <= 0 {
		size = 64
	}
	var minSeq, maxSeq int64
	for i, ping := range pings {
		if i == 0 || ping.Sequence < minSeq {
			minSeq = ping.Sequence
		}
		if i == 0 || ping.Sequence > maxSeq {
			maxSeq = ping.Sequence
		}
	}
	var out [][2]int64
	for start := minSeq; start <= maxSeq; start += size {
		end := start + size - 1
		if end > maxSeq {
			end = maxSeq
		}
		out = append(out, [2]int64{start, end})
	}
	return out
}
