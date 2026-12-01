package diagnosis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agenteval-platform/internal/domain"
)

func TestModelLoopDiagnosisOnSuccessfulTraceRequiresRepeatedArguments(t *testing.T) {
	judge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]string{"content": `{"category":"LOOP_STUCK","severity":"CRITICAL","summary":"model loop report"}`},
		}}})
	}))
	defer judge.Close()
	config := &domain.JudgeSettings{BaseURL: judge.URL, APIKey: "test"}
	for _, tc := range []struct {
		name, input, category, source string
	}{
		{"missing arguments", "", "AGENT_LOGIC", "RULE_ENGINE"},
		{"repeated arguments", "{}", "LOOP_STUCK", "LLM_ASSISTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := domain.Trace{Status: "OK"}
			var obs []domain.Observation
			for _, id := range []string{"a", "b", "c"} {
				obs = append(obs, domain.Observation{ID: id, Type: "TOOL", Name: "lookup", Input: tc.input, Status: "OK"})
			}
			d := NewEngine().Diagnose(context.Background(), &trace, obs, config, Options{})
			if d.Category != tc.category || d.AnalysisSource != tc.source {
				t.Fatalf("got %s / %s, want %s / %s", d.Category, d.AnalysisSource, tc.category, tc.source)
			}
			if d.AnalysisSource == "RULE_ENGINE" && (d.Severity == "CRITICAL" || d.Summary == "model loop report") {
				t.Fatal("unsupported model diagnosis overwrote the rule-based report")
			}
		})
	}
}
