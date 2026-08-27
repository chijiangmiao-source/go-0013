package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"nearshore-multibeam-correction-archive/internal/correction"
	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/normalize"
	"nearshore-multibeam-correction-archive/internal/profile"
	"nearshore-multibeam-correction-archive/internal/storage"
)

func registerAPI(mux *http.ServeMux, app *App) {
	mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "accepted_pings": app.Ingest.PingCount()})
	})
	mux.HandleFunc("/api/v1/legs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var leg domain.SurveyLeg
		if err := json.NewDecoder(r.Body).Decode(&leg); err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid leg body", nil))
			return
		}
		if leg.Version == 0 {
			leg.Version = 1
		}
		if leg.CreatedAt.IsZero() {
			leg.CreatedAt = time.Now().UTC()
		}
		app.Store.PutLeg(leg)
		if app.Durable != nil {
			if err := app.Durable.SaveLeg(r.Context(), leg); err != nil {
				writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, err.Error(), nil))
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"leg_id": leg.ID, "aggregate_version": leg.Version})
	})
	mux.HandleFunc("/api/v1/sonar-configs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var cfg domain.SonarConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid sonar config body", nil))
			return
		}
		if cfg.Version == 0 {
			cfg.Version = 1
		}
		app.Sonar = cfg
		if app.Durable != nil {
			if err := app.Durable.SaveSonarConfig(r.Context(), cfg); err != nil {
				writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, err.Error(), nil))
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"sonar_config_id": cfg.ID, "aggregate_version": cfg.Version})
	})
	mux.HandleFunc("/api/v1/profiles", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var item profile.Profile
		if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, "invalid profile body", nil))
			return
		}
		created, err := profile.Validate(item, profile.ValidationConfig{MaxSampleGapM: 200, MinSpeedMPS: 1350, MaxSpeedMPS: 1650})
		if err != nil {
			writeDomainError(w, err)
			return
		}
		app.Profiles = append(app.Profiles, created)
		app.Store.Profiles[created.ID] = created
		if app.Durable != nil {
			if err := app.Durable.SaveProfile(r.Context(), created); err != nil {
				writeError(w, domain.NewError(domain.CodeInvalidProfile, domain.ClassFatalInput, false, err.Error(), nil))
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"profile_id": created.ID, "version": created.Version, "content_hash": created.ContentHash})
	})
	mux.HandleFunc("/api/v1/lines/", func(w http.ResponseWriter, r *http.Request) {
		handleLine(w, r, app)
	})
	mux.HandleFunc("/api/v1/legs/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/lines") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var line domain.SurveyLine
		if err := json.NewDecoder(r.Body).Decode(&line); err != nil {
			writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid line body", nil))
			return
		}
		app.Store.PutLine(line)
		rev := app.Workflow.CreateRevision(domain.LineRevision{ID: line.ID + "-r1", LineID: line.ID, RevisionNo: 1})
		if app.Durable != nil {
			if err := app.Durable.SaveLine(r.Context(), line); err != nil {
				writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, err.Error(), nil))
				return
			}
			_ = app.Durable.SaveRevision(r.Context(), rev)
			persistEvents(r.Context(), app, rev.ID)
		}
		writeJSON(w, http.StatusCreated, map[string]any{"line_id": line.ID, "revision_id": rev.ID, "aggregate_version": rev.Version})
	})
	mux.HandleFunc("/api/v1/revisions/", func(w http.ResponseWriter, r *http.Request) {
		handleRevision(w, r, app)
	})
}

func handleRevision(w http.ResponseWriter, r *http.Request, app *App) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/revisions/")
	switch {
	case strings.HasSuffix(path, ":submit"):
		handleSubmit(w, r, app, strings.TrimSuffix(path, ":submit"))
	case strings.HasSuffix(path, ":start-correction"):
		handleStartCorrection(w, r, app, strings.TrimSuffix(path, ":start-correction"))
	case strings.HasSuffix(path, ":cancel"):
		handleCancel(w, r, app, strings.TrimSuffix(path, ":cancel"))
	case strings.HasSuffix(path, ":review"):
		handleReview(w, r, app, strings.TrimSuffix(path, ":review"))
	case strings.HasSuffix(path, ":seal"):
		handleSeal(w, r, app, strings.TrimSuffix(path, ":seal"))
	case strings.HasSuffix(path, ":void"):
		handleVoid(w, r, app, strings.TrimSuffix(path, ":void"))
	case strings.HasSuffix(path, "/successors"):
		handleSuccessor(w, r, app, strings.TrimSuffix(path, "/successors"))
	case strings.HasSuffix(path, "/events"):
		id := strings.TrimSuffix(path, "/events")
		writeJSON(w, http.StatusOK, app.Workflow.Events(id))
	case strings.HasSuffix(path, "/results"):
		id := strings.TrimSuffix(path, "/results")
		if app.Durable != nil {
			if beams, err := app.Durable.LoadResults(r.Context(), id); err == nil {
				writeJSON(w, http.StatusOK, beams)
				return
			}
		}
		writeJSON(w, http.StatusOK, app.Store.ResultsFor(id))
	case strings.HasSuffix(path, "/matches"):
		id := strings.TrimSuffix(path, "/matches")
		writeJSON(w, http.StatusOK, matchForRevision(r.Context(), app, id))
	case strings.HasSuffix(path, "/manifest"):
		id := strings.TrimSuffix(path, "/manifest")
		if app.Durable != nil {
			if manifest, ok, err := app.Durable.LoadManifest(r.Context(), id); err == nil && ok {
				writeJSON(w, http.StatusOK, manifest)
				return
			}
		}
		writeJSON(w, http.StatusOK, app.Store.Manifests[id])
	default:
		id := strings.TrimSuffix(path, "/")
		if rev, ok := app.Workflow.Get(id); ok {
			writeJSON(w, http.StatusOK, rev)
			return
		}
		writeError(w, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "revision not found", nil))
	}
}

func handleLine(w http.ResponseWriter, r *http.Request, app *App) {
	if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/conflicts") {
		lineID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/lines/"), "/conflicts")
		writeJSON(w, http.StatusOK, app.Ingest.Conflicts(lineID))
		return
	}
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/pings:batch") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	lineID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/lines/"), "/pings:batch")
	rev, ok := currentRevisionForLine(app, lineID)
	if !ok {
		writeError(w, domain.NewError(domain.CodeVersionStale, domain.ClassConcurrency, false, "line revision not found", nil))
		return
	}
	var body struct {
		Pings []domain.PingObservation `json:"pings"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Pings) == 0 {
		writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, "invalid ping batch body", nil))
		return
	}
	receipts, err := app.Ingest.ReceiveBatch(r.Context(), rev, body.Pings, app.Sonar)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if app.Durable != nil {
		for _, raw := range body.Pings {
			ping, err := normalize.CanonicalPing(raw, app.Sonar)
			if err != nil {
				writeDomainError(w, err)
				return
			}
			if err := app.Durable.SavePing(r.Context(), ping, raw, true); err != nil {
				writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, err.Error(), nil))
				return
			}
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"receipts": receipts, "aggregate_version": rev.Version})
}

func persistRevision(ctx context.Context, app *App, rev domain.LineRevision) {
	if app.Durable == nil {
		return
	}
	_ = app.Durable.SaveRevision(ctx, rev)
	persistEvents(ctx, app, rev.ID)
}

func persistEvents(ctx context.Context, app *App, revisionID string) {
	if app.Durable == nil {
		return
	}
	for _, event := range app.Workflow.Events(revisionID) {
		_ = app.Durable.SaveEvent(ctx, event)
	}
}

func currentRevisionForLine(app *App, lineID string) (domain.LineRevision, bool) {
	var best domain.LineRevision
	for _, rev := range app.Workflow.RevisionSnapshot() {
		if rev.LineID == lineID && rev.RevisionNo >= best.RevisionNo {
			best = rev
		}
	}
	return best, best.ID != ""
}

func writeDomainError(w http.ResponseWriter, err error) {
	if appErr, ok := err.(*domain.AppError); ok {
		writeError(w, appErr)
		return
	}
	writeError(w, domain.NewError(domain.CodeInvalidObservation, domain.ClassFatalInput, false, err.Error(), nil))
}

func matchForRevision(_ context.Context, app *App, revisionID string) profile.Decision {
	rev, ok := app.Workflow.Get(revisionID)
	if !ok {
		return profile.Decision{Code: domain.CodeVersionStale}
	}
	navPings := app.Ingest.PingsForLine(rev.LineID)
	nav := make([]domain.NavPoint, 0, len(navPings))
	var maxDepth int64
	for _, ping := range navPings {
		nav = append(nav, domain.NavPoint{LatitudeDeg: float64(ping.LatitudeE7) / 1e7, LongitudeDeg: float64(ping.LongitudeE7) / 1e7, TimeUTC: time.UnixMilli(ping.ObservedUnixMS)})
		for _, beam := range ping.Beams {
			if beam.EstimatedDepthMM > maxDepth {
				maxDepth = beam.EstimatedDepthMM
			}
		}
	}
	decision, _ := profile.Match(app.Profiles, defaultMatchConfig(), time.Now().Add(-time.Hour), time.Now().Add(time.Hour), nav, false, maxDepth)
	return decision
}

func defaultMatchConfig() profile.MatchConfig {
	return profile.MatchConfig{Version: 1, MaxTimeDistanceMS: 86_400_000, MaxSpaceDistanceMM: 20_000_000, MinQuality: profile.QualityC, DepthMarginMM: 10_000, TimeWeight: 2, SpaceWeight: 2, CoverageWeight: 1, QualityWeight: 1}
}

func defaultRuleConfig() correction.RuleConfig {
	return correction.RuleConfig{MaxCenterDepthDeltaMM: 8000, MaxInvalidRatio: 0.25, MinCoverageRatio: 0.5, MaxJumpRatio: 0.2}
}

var _ = storage.Manifest{}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err *domain.AppError) {
	status := http.StatusBadRequest
	if err.Class == domain.ClassConcurrency {
		status = http.StatusConflict
	}
	writeJSON(w, status, err)
}
