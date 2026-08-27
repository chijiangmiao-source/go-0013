package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nearshore-multibeam-correction-archive/internal/api"
	"nearshore-multibeam-correction-archive/internal/domain"
)

func TestFrontendAndBackendStateAreServedTogether(t *testing.T) {
	app := api.NewApp(func() time.Time { return time.Unix(1000, 0) })
	server := httptest.NewServer(api.NewServer(app, api.Options{StaticFS: os.DirFS("../../frontend/dist")}))
	defer server.Close()

	body := get(t, server.URL+"/")
	if !strings.Contains(body, "Nearshore Multibeam Archive") || !strings.Contains(body, "/assets/") {
		t.Fatalf("frontend page was not served from built assets: %s", body)
	}
	matches, err := filepath.Glob("../../frontend/dist/assets/index-*.js")
	if err != nil || len(matches) == 0 {
		t.Fatalf("built frontend script not found: %v", err)
	}
	script := get(t, server.URL+"/assets/"+filepath.Base(matches[0]))
	if !strings.Contains(script, "Correction and archive console") || !strings.Contains(script, "/api/v1/health") {
		t.Fatalf("frontend script does not expose live backend state call: %s", script)
	}
	health := get(t, server.URL+"/api/v1/health")
	if !strings.Contains(health, `"status":"ok"`) {
		t.Fatalf("unexpected health response: %s", health)
	}
}

func TestRevisionQueryAndEventsEndpoint(t *testing.T) {
	app := api.NewApp(func() time.Time { return time.Unix(1000, 0) })
	server := httptest.NewServer(api.NewServer(app, api.Options{}))
	defer server.Close()
	line := domain.SurveyLine{ID: "line-1", LegID: "leg-1"}
	body, _ := json.Marshal(line)
	resp, err := http.Post(server.URL+"/api/v1/legs/leg-1/lines", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected created line, got %d", resp.StatusCode)
	}
	revision := get(t, server.URL+"/api/v1/revisions/line-1-r1")
	if !strings.Contains(revision, `"status":"RECEIVING"`) {
		t.Fatalf("unexpected revision response: %s", revision)
	}
	events := get(t, server.URL+"/api/v1/revisions/line-1-r1/events")
	if !strings.Contains(events, `"reason":"created"`) {
		t.Fatalf("unexpected events response: %s", events)
	}
}

func get(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned %d: %s", url, resp.StatusCode, body)
	}
	return string(body)
}
