package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agenteval-platform/internal/api"
	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/runner"
	"agenteval-platform/internal/storage/sqlite"
)

func TestCompleteCallLogsPersistAndFilterWithoutLeakingCredentials(t *testing.T) {
	store, err := sqlite.NewStore(filepath.Join(t.TempDir(), "logs.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, _ = store.EnsureDefaultProject(context.Background())
	engine := evaluator.NewEngine()
	router := api.NewServer(store, engine, runner.NewExperimentRunner(store, engine), "").Router()
	start := time.Now().UTC()
	long := "CONTEXT_BEGIN " + strings.Repeat("完整输入。", 30000) + " CONTEXT_END"
	trace := domain.Trace{ID: "tr_logs", Name: "failed agent", SessionID: "session-logs", Status: "ERROR", StartedAt: start, EndedAt: start.Add(time.Second), Metadata: map[string]any{"folio.turn_id": "turn-logs"}, Observations: []domain.Observation{
		{ID: "root", Type: "AGENT", Name: "agent", Status: "ERROR", StartTime: start, EndTime: start.Add(time.Second)},
		{ID: "llm", ParentObservationID: "root", Type: "LLM", Name: "answer", Input: long, Output: "partial output", Status: "ERROR", StartTime: start, EndTime: start.Add(time.Second), Attributes: map[string]any{"doraeval.call.request": map[string]any{"instructions": long, "headers": map[string]any{"Authorization": "Bearer private-auth"}}, "doraeval.error": map[string]any{"message": "provider failure", "httpStatus": 429, "requestId": "req-logs", "stacktrace": "caller -> gateway -> provider", "details": map[string]any{"api_key": "private-key"}}}},
		{ID: "http", ParentObservationID: "llm", Type: "TOOL", Name: "provider HTTP", Status: "ERROR", StartTime: start, EndTime: start.Add(time.Second)},
	}}
	payload, _ := json.Marshal(map[string]any{"traces": []domain.Trace{trace}})
	for repeat := 0; repeat < 2; repeat++ {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/batch", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/traces/tr_logs/logs", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, value := range []string{"CONTEXT_END", "req-logs", "429", "partial output"} {
		if !strings.Contains(w.Body.String(), value) {
			t.Fatal("incomplete call log", value)
		}
	}
	for _, secret := range []string{"private-auth", "private-key"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("credential leaked", secret)
		}
	}
	var logs struct {
		Entries []domain.Observation `json:"entries"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &logs)
	parents := map[string]string{}
	for _, entry := range logs.Entries {
		parents[entry.ID] = entry.ParentObservationID
		if entry.ID == "llm" {
			detail, ok := entry.Attributes["doraeval.error"].(map[string]any)
			if !ok || detail["stacktrace"] != "caller -> gateway -> provider" {
				t.Fatal("call stack was not preserved", detail)
			}
		}
	}
	if len(logs.Entries) != 3 || parents["llm"] != "root" || parents["http"] != "llm" {
		t.Fatal("retry lost or duplicated the call tree", parents)
	}
	list := httptest.NewRecorder()
	router.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/v1/traces?session_id=session-logs&turn_id=turn-logs&status=ERROR", nil))
	var page struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &page)
	if page.Total != 1 {
		t.Fatal("session/turn filters failed", list.Body.String())
	}
	wrong := httptest.NewRecorder()
	router.ServeHTTP(wrong, httptest.NewRequest(http.MethodGet, "/api/v1/traces/tr_logs/logs?project_id=another-project", nil))
	if wrong.Code != 404 {
		t.Fatal("logs crossed project boundary")
	}
}
