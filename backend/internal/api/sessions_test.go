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

func TestSessionAggregationMultiTurnListDetailAndIsolation(t *testing.T) {
	store, err := sqlite.NewStore(filepath.Join(t.TempDir(), "sessions.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, _ = store.EnsureDefaultProject(context.Background())

	engine := evaluator.NewEngine()
	router := api.NewServer(store, engine, runner.NewExperimentRunner(store, engine), "").Router()

	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	traces := []domain.Trace{
		{
			ID: "tr_s1_t1", SessionID: "sess_multi_001", Name: "FolioReaderAgent", Status: "OK",
			Input: "介绍一下 MCP 架构", Output: "MCP 包含 Client 与 Server。", AgentVersion: "v2.4",
			TotalLatencyMs: 1200, InputTokens: 500, OutputTokens: 200, TotalTokens: 700, TotalCostUSD: 0.001,
			StartedAt: base, EndedAt: base.Add(1200 * time.Millisecond),
			Observations: []domain.Observation{
				{ID: "sp_1", Type: "TOOL", Name: "route_question", Status: "OK", LatencyMs: 200, StartTime: base, EndTime: base.Add(200 * time.Millisecond)},
			},
		},
		{
			ID: "tr_s1_t2", SessionID: "sess_multi_001", Name: "FolioReaderAgent", Status: "ERROR",
			Input: "那鉴权怎么实现？", Output: "", AgentVersion: "v2.4",
			TotalLatencyMs: 3800, InputTokens: 1200, OutputTokens: 0, TotalTokens: 1200, TotalCostUSD: 0.002,
			StartedAt: base.Add(10 * time.Second), EndedAt: base.Add(13800 * time.Millisecond),
			Observations: []domain.Observation{
				{ID: "sp_2", Type: "TOOL", Name: "route_question", Status: "OK", LatencyMs: 150, StartTime: base.Add(10 * time.Second), EndTime: base.Add(10150 * time.Millisecond)},
				{
					ID: "sp_3", Type: "TOOL", Name: "provider_http", Status: "ERROR", StatusMessage: "502 bad gateway", LatencyMs: 3500,
					StartTime: base.Add(10200 * time.Millisecond), EndTime: base.Add(13700 * time.Millisecond),
					Attributes: map[string]any{"Authorization": "Bearer sk-session-secret-123456"},
				},
			},
		},
		{
			ID: "tr_s2_t1", SessionID: "sess_single_002", Name: "FolioReaderAgent", Status: "OK",
			Input: "单轮问题", Output: "单轮回答", AgentVersion: "v2.4",
			TotalLatencyMs: 800, InputTokens: 300, OutputTokens: 100, TotalTokens: 400, TotalCostUSD: 0.0005,
			StartedAt: base.Add(20 * time.Second), EndedAt: base.Add(20800 * time.Millisecond),
		},
	}

	payload, _ := json.Marshal(map[string]any{"traces": traces})
	iw := httptest.NewRecorder()
	ireq := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/batch", bytes.NewReader(payload))
	ireq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(iw, ireq)
	if iw.Code != http.StatusOK {
		t.Fatalf("ingest failed: %d %s", iw.Code, iw.Body.String())
	}

	// List all sessions
	lw := httptest.NewRecorder()
	router.ServeHTTP(lw, httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil))
	if lw.Code != http.StatusOK {
		t.Fatalf("list sessions failed: %d %s", lw.Code, lw.Body.String())
	}
	var listResp struct {
		Items []domain.SessionSummary `json:"items"`
		Total int                     `json:"total"`
	}
	if err := json.Unmarshal(lw.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list sessions: %v", err)
	}
	if listResp.Total != 2 || len(listResp.Items) != 2 {
		t.Fatalf("expected 2 sessions, got %+v", listResp)
	}

	// Filter multi-turn only (min_turns=2) + status=ERROR
	mw := httptest.NewRecorder()
	router.ServeHTTP(mw, httptest.NewRequest(http.MethodGet, "/api/v1/sessions?min_turns=2&status=ERROR", nil))
	var multiResp struct {
		Items []domain.SessionSummary `json:"items"`
		Total int                     `json:"total"`
	}
	_ = json.Unmarshal(mw.Body.Bytes(), &multiResp)
	if multiResp.Total != 1 || multiResp.Items[0].SessionID != "sess_multi_001" {
		t.Fatalf("expected only sess_multi_001, got %+v", multiResp)
	}
	s1 := multiResp.Items[0]
	if s1.TurnCount != 2 || s1.ErrorCount != 1 || s1.TotalTokens != 1900 || s1.TotalLatencyMs != 5000 {
		t.Fatalf("unexpected session rollup: %+v", s1)
	}
	if s1.FirstInput != "介绍一下 MCP 架构" || s1.LastInput != "那鉴权怎么实现？" {
		t.Fatalf("unexpected first/last turn inputs: %+v", s1)
	}

	// Session detail with chronological turns, tool usage rollup & redaction
	dw := httptest.NewRecorder()
	router.ServeHTTP(dw, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/sess_multi_001", nil))
	if dw.Code != http.StatusOK {
		t.Fatalf("get session detail failed: %d %s", dw.Code, dw.Body.String())
	}
	if strings.Contains(dw.Body.String(), "sk-session-secret-123456") {
		t.Fatalf("secret leaked in session detail response")
	}
	var detail domain.SessionDetail
	_ = json.Unmarshal(dw.Body.Bytes(), &detail)
	if len(detail.Turns) != 2 || detail.Turns[0].ID != "tr_s1_t1" || detail.Turns[1].ID != "tr_s1_t2" {
		t.Fatalf("expected chronological turns [tr_s1_t1, tr_s1_t2], got %+v", detail.Turns)
	}
	if detail.ToolUsage["route_question"] != 2 || detail.ToolUsage["provider_http"] != 1 {
		t.Fatalf("unexpected tool usage rollup: %+v", detail.ToolUsage)
	}

	// Project boundary isolation
	wrongW := httptest.NewRecorder()
	router.ServeHTTP(wrongW, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/sess_multi_001?project_id=other", nil))
	if wrongW.Code != http.StatusNotFound {
		t.Fatalf("expected 404 across project boundary, got %d", wrongW.Code)
	}
}
