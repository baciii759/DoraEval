package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"agenteval-platform/internal/api"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/runner"
	"agenteval-platform/internal/seed"
	"agenteval-platform/internal/storage/sqlite"
	"github.com/gin-gonic/gin"
)

func TestFullPlatformAPIFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := sqlite.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	eng := evaluator.NewEngine()
	expRunner := runner.NewExperimentRunner(store, eng)
	if err := seed.SeedDemoData(context.Background(), store, expRunner); err != nil {
		t.Fatalf("seed: %v", err)
	}

	srv := api.NewServer(store, eng, expRunner, "")
	router := srv.Router()

	// 1. OTLP Ingest
	otlpBody := `{
		"resourceSpans": [{
			"resource": {"attributes": [{"key":"service.name","value":{"stringValue":"otel-test-agent"}}]},
			"scopeSpans": [{"spans": [
				{"traceId":"tr_otlp_001","spanId":"sp_1","name":"invoke_agent TestAgent","startTimeUnixNano":"1700000000000000000","endTimeUnixNano":"1700000001500000000","status":{"code":1},"attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"invoke_agent"}},{"key":"input.value","value":{"stringValue":"查天气"}},{"key":"output.value","value":{"stringValue":"北京晴 22°C"}}]},
				{"traceId":"tr_otlp_001","spanId":"sp_2","parentSpanId":"sp_1","name":"execute_tool get_weather","startTimeUnixNano":"1700000000200000000","endTimeUnixNano":"1700000000600000000","status":{"code":1},"attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"execute_tool"}},{"key":"gen_ai.tool.name","value":{"stringValue":"get_weather"}}]}
			]}]
		}]
	}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/traces", bytes.NewBufferString(otlpBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("OTLP ingest status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. Verify Trace Graph endpoint
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/traces/tr_otlp_001/graph", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("graph status=%d", w.Code)
	}
	var graphResp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &graphResp)
	if len(graphResp["nodes"].([]any)) != 2 {
		t.Fatalf("expected 2 graph nodes, got %v", graphResp)
	}

	// 3. Compare Seeded Experiments (v1 vs v2)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/experiments/compare?ids=exp_baseline_v1,exp_candidate_v2", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("compare status=%d body=%s", w.Code, w.Body.String())
	}

	// 4. CI/CD Gate Check
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/experiments/exp_candidate_v2/gate-check", bytes.NewBufferString(`{}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("gate-check status=%d", w.Code)
	}

	// 5. Calibration Report
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/evaluators/ev_task_comp/calibration", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("calibration status=%d body=%s", w.Code, w.Body.String())
	}

	// 6. Overview Analytics
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/analytics/overview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("overview status=%d", w.Code)
	}
}
