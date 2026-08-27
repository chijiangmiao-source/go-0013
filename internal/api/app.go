package api

import (
	"context"
	"time"

	"nearshore-multibeam-correction-archive/internal/domain"
	"nearshore-multibeam-correction-archive/internal/ingest"
	"nearshore-multibeam-correction-archive/internal/profile"
	"nearshore-multibeam-correction-archive/internal/storage"
	"nearshore-multibeam-correction-archive/internal/workflow"
)

type App struct {
	Ingest   *ingest.Service
	Store    *storage.Memory
	Durable  *storage.SQLite
	Workflow *workflow.Engine
	Sonar    domain.SonarConfig
	Profiles []profile.Profile
}

func NewApp(now func() time.Time) *App {
	return &App{
		Ingest:   ingest.NewService(),
		Store:    storage.NewMemory(),
		Workflow: workflow.NewEngine(now),
		Sonar: domain.SonarConfig{
			ID:                 "default",
			Version:            1,
			MaxAbsBeamAngleRad: 1.4,
			MinTravelTimeSec:   0.001,
			MaxTravelTimeSec:   2,
			MinDepthM:          0,
			MaxDepthM:          500,
		},
	}
}

func NewPersistentApp(ctx context.Context, dbPath string, now func() time.Time) (*App, error) {
	app := NewApp(now)
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		return nil, err
	}
	app.Durable = store
	if err := store.SaveSonarConfig(ctx, app.Sonar); err != nil {
		_ = store.Close()
		return nil, err
	}
	revisions, err := store.LoadRevisions(ctx)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	for _, rev := range revisions {
		app.Workflow.ImportRevision(rev)
	}
	events, err := store.LoadEvents(ctx)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	if len(events) > 0 {
		app.Workflow.ImportEvents(events)
	}
	profiles, err := store.LoadProfiles(ctx)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	app.Profiles = profiles
	_, err = store.Recover(ctx, time.Now().UTC(), 3)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	return app, nil
}

func (a *App) Close() error {
	if a == nil || a.Durable == nil {
		return nil
	}
	return a.Durable.Close()
}
