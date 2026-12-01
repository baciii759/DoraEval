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
	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/runner"
	"agenteval-platform/internal/seed"
	"agenteval-platform/internal/storage/sqlite"
	"github.com/gin-gonic/gin"
	mcpSDK "github.com/modelcontextprotocol/go-sdk/mcp"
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
	if err := seed.EnsureDefaults(context.Background(), store); err != nil {
		t.Fatalf("init defaults: %v", err)
	}

	srv := api.NewServer(store, eng, expRunner, "")
	router := srv.Router()

	// Verify clean zero-mock startup state
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/analytics/overview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("overview status=%d", w.Code)
	}
	var ov domain.OverviewMetrics
	_ = json.Unmarshal(w.Body.Bytes(), &ov)
	if ov.TotalTraces != 0 {
		t.Fatalf("expected 0 traces on fresh DB, got %d", ov.TotalTraces)
	}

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
	w = httptest.NewRecorder()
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

	// 3. Create Dataset, Item, and real HTTP Webhook test server for an end-to-end experiment
	agentStub := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"output": "北京晴 22°C",
			"tools":  []string{"get_weather"},
		})
	}))
	defer agentStub.Close()

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/datasets", bytes.NewBufferString(`{"name":"Weather Suite"}`)))
	var ds domain.Dataset
	_ = json.Unmarshal(w.Body.Bytes(), &ds)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/datasets/"+ds.ID+"/items", bytes.NewBufferString(`{"input":"查天气","expected_output":"北京晴 22°C","expected_trajectory":["get_weather"]}`)))

	w = httptest.NewRecorder()
	tgtJSON, _ := json.Marshal(map[string]any{
		"name": "WeatherWebhookAgent", "type": "HTTP_WEBHOOK", "endpoint_url": agentStub.URL, "prompt_version": "v1.0",
	})
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/targets", bytes.NewReader(tgtJSON)))
	var tgt domain.AgentTarget
	_ = json.Unmarshal(w.Body.Bytes(), &tgt)

	expJSON, _ := json.Marshal(map[string]any{
		"name": "Weather Regression", "dataset_id": ds.ID, "target_id": tgt.ID,
		"evaluator_ids": []string{"ev_traj_match", "ev_loop_detect", "ev_pii_guard"}, "trials_per_item": 2, "auto_run": false,
	})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/experiments", bytes.NewReader(expJSON)))
	var exp domain.Experiment
	_ = json.Unmarshal(w.Body.Bytes(), &exp)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/experiments/"+exp.ID+"/run?sync=true", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("run experiment status=%d body=%s", w.Code, w.Body.String())
	}

	// 4. CI Gate Check
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/experiments/"+exp.ID+"/gate-check", bytes.NewBufferString(`{"rules":[{"metric":"pass_at_1","operator":">=","value":1.0}]}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("gate-check status=%d", w.Code)
	}
	var gate domain.GateCheckResult
	_ = json.Unmarshal(w.Body.Bytes(), &gate)
	if !gate.Passed {
		t.Fatalf("expected gate check pass, got %+v", gate)
	}

	// 5. Hosted System Prompt: create, version, render by slug
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/prompts", bytes.NewBufferString(`{"name":"Support System","slug":"support-sys","content":"You are {{role}} for {{brand}}."}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create prompt status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/prompts/by-slug/support-sys?var_role=Agent&var_brand=DoraEval", nil))
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("You are Agent for DoraEval.")) {
		t.Fatalf("prompt by-slug render failed: %s", w.Body.String())
	}

	// 6. Hosted Skill (SKILL.md) + raw export
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/skills", bytes.NewBufferString(`{"name":"Code Review","slug":"code-review","description":"Strict PR review","skill_md":"# Steps\n1. Check tests"}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create skill status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/skills/by-slug/code-review/raw", nil))
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("name: code-review")) {
		t.Fatalf("skill raw export failed: %s", w.Body.String())
	}

	// 7. Hosted MCP Server + real JSON-RPC tools/list Ping + Runtime Bundle
	server := mcpSDK.NewServer(&mcpSDK.Implementation{Name: "fixture", Version: "1"}, nil)
	server.AddTool(&mcpSDK.Tool{Name: "query_order", Description: "Fetch order details", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcpSDK.CallToolRequest) (*mcpSDK.CallToolResult, error) {
		t.Error("probe must only discover tools")
		return nil, nil
	})
	mcpStub := httptest.NewServer(mcpSDK.NewStreamableHTTPHandler(func(*http.Request) *mcpSDK.Server { return server }, nil))
	defer mcpStub.Close()

	mcpPayload, _ := json.Marshal(map[string]any{
		"name": "Order MCP", "slug": "order-mcp", "transport": "streamable_http", "endpoint_url": mcpStub.URL,
	})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/mcp-servers", bytes.NewReader(mcpPayload)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create mcp status=%d body=%s", w.Code, w.Body.String())
	}
	var mcp domain.MCPServer
	_ = json.Unmarshal(w.Body.Bytes(), &mcp)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/mcp-servers/"+mcp.ID+"/ping", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ping mcp status=%d", w.Code)
	}
	var pinged domain.MCPServer
	_ = json.Unmarshal(w.Body.Bytes(), &pinged)
	if pinged.HealthStatus != "HEALTHY" || len(pinged.Tools) != 1 || pinged.Tools[0].Name != "query_order" {
		t.Fatalf("expected HEALTHY mcp with 1 discovered tool, got %+v", pinged)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/registry/bundle?prompt_slug=support-sys&skill_slugs=code-review&mcp_slugs=order-mcp", nil))
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("order-mcp")) {
		t.Fatalf("bundle failed: %s", w.Body.String())
	}
}
