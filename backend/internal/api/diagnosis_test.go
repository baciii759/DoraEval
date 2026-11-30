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

func TestErrorTraceDiagnosisPersistsRedactsAndSupportsLifecycle(t *testing.T) {
	store, err := sqlite.NewStore(filepath.Join(t.TempDir(), "diag.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, _ = store.EnsureDefaultProject(context.Background())

	engine := evaluator.NewEngine()
	router := api.NewServer(store, engine, runner.NewExperimentRunner(store, engine), "").Router()

	start := time.Now().UTC()
	trace := domain.Trace{
		ID:             "tr_err_502",
		Name:           "FolioReaderAgent",
		Status:         "ERROR",
		Input:          "那 MCP 集成是怎么实现的",
		TotalLatencyMs: 138500,
		TotalTokens:    10490,
		AgentVersion:   "2.3.1+test",
		StartedAt:      start,
		EndedAt:        start.Add(138 * time.Second),
		Observations: []domain.Observation{
			{
				ID: "sp_root", Type: "AGENT", Name: "FolioReaderAgent", Status: "ERROR",
				StatusMessage: "OpenAI 暂时无法响应此次提问，请稍后重试",
				StartTime:     start, EndTime: start.Add(138 * time.Second), LatencyMs: 138500,
			},
			{
				ID: "sp_tok", ParentObservationID: "sp_root", Type: "TOOL", Name: "count model input tokens", Status: "ERROR",
				StatusMessage: "token count timeout",
				StartTime:     start.Add(time.Second), EndTime: start.Add(13 * time.Second), LatencyMs: 12013,
			},
			{
				ID: "sp_llm", ParentObservationID: "sp_root", Type: "LLM", Name: "chat gpt-5.2-extra", Model: "gpt-5.2-extra", Status: "ERROR",
				StatusMessage: "gateway 502",
				StartTime:     start.Add(14 * time.Second), EndTime: start.Add(138 * time.Second), LatencyMs: 124925,
			},
			{
				ID: "sp_gw", ParentObservationID: "sp_llm", Type: "TOOL", Name: "AI gateway HTTP", Status: "ERROR",
				StartTime: start.Add(14 * time.Second), EndTime: start.Add(138 * time.Second), LatencyMs: 124800,
				Attributes: map[string]any{
					"doraeval.call.request": map[string]any{"headers": map[string]any{"Authorization": "Bearer sk-secret-should-not-leak-999999"}},
				},
			},
			{
				ID: "sp_prov", ParentObservationID: "sp_gw", Type: "TOOL", Name: "provider HTTP failure", Status: "ERROR",
				StartTime: start.Add(14 * time.Second), EndTime: start.Add(138 * time.Second), LatencyMs: 124661,
				Attributes: map[string]any{
					"doraeval.error": map[string]any{
						"message": "bad gateway from upstream",
						"details": map[string]any{"httpStatus": 502, "requestId": "req-502-xyz", "stage": "upstream_http", "api_key": "sk-very-secret-key-123456"},
					},
				},
			},
		},
	}

	ingestBody, _ := json.Marshal(map[string]any{"traces": []domain.Trace{trace}})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/batch", bytes.NewReader(ingestBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ingest failed: %d %s", w.Code, w.Body.String())
	}

	// Trigger diagnosis (rule engine since no judge key configured in test DB)
	diagReqBody, _ := json.Marshal(map[string]any{"extra_context": "刚切换网关线路"})
	dw := httptest.NewRecorder()
	dreq := httptest.NewRequest(http.MethodPost, "/api/v1/traces/tr_err_502/diagnose", bytes.NewReader(diagReqBody))
	dreq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(dw, dreq)
	if dw.Code != http.StatusOK {
		t.Fatalf("diagnose failed: %d %s", dw.Code, dw.Body.String())
	}

	var diag domain.TraceDiagnosis
	if err := json.Unmarshal(dw.Body.Bytes(), &diag); err != nil {
		t.Fatalf("invalid diagnosis response: %v", err)
	}
	if diag.ID == "" || diag.TraceID != "tr_err_502" {
		t.Fatalf("unexpected diagnosis id/trace: %+v", diag)
	}
	if diag.Category != "NETWORK_GATEWAY" {
		t.Fatalf("expected NETWORK_GATEWAY for 502 gateway failure, got %s", diag.Category)
	}
	if diag.Severity != "CRITICAL" {
		t.Fatalf("expected CRITICAL severity, got %s", diag.Severity)
	}
	if len(diag.ErrorChain) < 3 {
		t.Fatalf("expected multi-hop error propagation chain, got %v", diag.ErrorChain)
	}
	if len(diag.Evidence) == 0 || len(diag.Suggestions) == 0 {
		t.Fatalf("expected evidence and suggestions, got %+v", diag)
	}
	for _, secret := range []string{"sk-secret-should-not-leak-999999", "sk-very-secret-key-123456"} {
		if strings.Contains(dw.Body.String(), secret) {
			t.Fatalf("secret leaked in diagnosis output: %s", secret)
		}
	}

	// Verify LLM-assisted mode with mock OpenAI-compatible server
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": `{"severity":"CRITICAL","category":"NETWORK_GATEWAY","summary":"上游模型网关返回 HTTP 502，导致 FolioReaderAgent 阻塞 138s 后中断。","root_cause":"provider HTTP failure 返回 502，沿 AI gateway HTTP -> chat gpt-5.2-extra -> FolioReaderAgent 冒泡。","error_chain":["provider HTTP failure (502)","AI gateway HTTP","chat gpt-5.2-extra","FolioReaderAgent"],"evidence":[{"span_id":"sp_prov","span_name":"provider HTTP failure","span_type":"TOOL","finding":"HTTP 502 bad gateway"}],"suggestions":[{"priority":"P0","owner":"网关与上游模型","action":"检查上游网关 502 日志并配置备用通道"}]}`,
				},
			}},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer mockLLM.Close()

	_ = store.SaveJudgeSettings(context.Background(), &domain.JudgeSettings{
		Provider: "openai_compatible",
		BaseURL:  mockLLM.URL,
		Model:    "deepseek-chat",
		APIKey:   "test-key",
	})

	lw := httptest.NewRecorder()
	router.ServeHTTP(lw, httptest.NewRequest(http.MethodPost, "/api/v1/traces/tr_err_502/diagnose", bytes.NewReader([]byte(`{}`))))
	if lw.Code != http.StatusOK {
		t.Fatalf("llm diagnose failed: %d %s", lw.Code, lw.Body.String())
	}
	var llmDiag domain.TraceDiagnosis
	_ = json.Unmarshal(lw.Body.Bytes(), &llmDiag)
	if llmDiag.AnalysisSource != "LLM_ASSISTED" || llmDiag.Model != "deepseek-chat" {
		t.Fatalf("expected LLM_ASSISTED with deepseek-chat, got %s / %s", llmDiag.AnalysisSource, llmDiag.Model)
	}

	// List saved diagnoses for this trace (should have 2)
	listW := httptest.NewRecorder()
	router.ServeHTTP(listW, httptest.NewRequest(http.MethodGet, "/api/v1/traces/tr_err_502/diagnoses", nil))
	var byTrace struct {
		Items []domain.TraceDiagnosis `json:"items"`
		Total int                     `json:"total"`
	}
	_ = json.Unmarshal(listW.Body.Bytes(), &byTrace)
	if byTrace.Total != 2 {
		t.Fatalf("expected 2 saved diagnoses for trace, got %d", byTrace.Total)
	}

	// Update status & note via PATCH
	patchW := httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/diagnoses/"+llmDiag.ID, bytes.NewReader([]byte(`{"status":"RESOLVED","note":"已切换备用网关并添加 45s 超时"}`)))
	patchReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(patchW, patchReq)
	if patchW.Code != http.StatusOK {
		t.Fatalf("patch failed: %d %s", patchW.Code, patchW.Body.String())
	}

	// Global list filter
	globalW := httptest.NewRecorder()
	router.ServeHTTP(globalW, httptest.NewRequest(http.MethodGet, "/api/v1/diagnoses?status=RESOLVED&category=NETWORK_GATEWAY", nil))
	var globalResp struct {
		Items         []domain.TraceDiagnosis `json:"items"`
		Total         int                     `json:"total"`
		ResolvedCount int                     `json:"resolved_count"`
		LLMCount      int                     `json:"llm_count"`
	}
	_ = json.Unmarshal(globalW.Body.Bytes(), &globalResp)
	if globalResp.Total != 1 || globalResp.ResolvedCount != 1 || globalResp.LLMCount != 1 || globalResp.Items[0].Note == "" {
		t.Fatalf("unexpected global diagnoses filter response: %+v", globalResp)
	}

	// Delete one diagnosis record
	delW := httptest.NewRecorder()
	router.ServeHTTP(delW, httptest.NewRequest(http.MethodDelete, "/api/v1/diagnoses/"+diag.ID, nil))
	if delW.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", delW.Code, delW.Body.String())
	}
}
