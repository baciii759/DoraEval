package evaluator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agenteval-platform/internal/domain"
)

func gradeCase(typ, mode string, input EvalInput) domain.Score {
	return NewEngine().Evaluate(context.Background(), &domain.Evaluator{ID: "fixture", Type: typ, MetricKey: mode, PassThreshold: 0.75, Config: map[string]any{"mode": mode}}, input, nil)
}

func TestNoEvidenceAndExactMatch(t *testing.T) {
	for _, tc := range []struct{ mode, actual, expected, want string }{{"exact_match", "do not approve request", "approve request", "FAIL"}, {"exact_match", "approve request", "approve request", "PASS"}, {"exact_match", "APPROVE", "approve", "FAIL"}, {"keyword_overlap", "answer", "", "UNKNOWN"}, {"regex", "answer", "", "ERROR"}, {"undefined", "answer", "", "ERROR"}} {
		sc := gradeCase("DETERMINISTIC", tc.mode, EvalInput{ActualOutput: tc.actual, ExpectedOutput: tc.expected})
		if sc.Outcome != tc.want || sc.Passed != (tc.want == "PASS") || sc.EvaluatorVersion == "" {
			t.Fatalf("%s: %+v", tc.mode, sc)
		}
	}
}

func TestJudgeUnknownAndMalformedVerdicts(t *testing.T) {
	for _, tc := range []struct{ response, expected string }{{`{"score":0.9,"verdict":"UNKNOWN","reasoning":"missing evidence"}`, "UNKNOWN"}, {`{"score":1,"verdict":"FAIL","reasoning":"policy"}`, "FAIL"}, {`{"score":2,"verdict":"PASS"}`, "ERROR"}, {`{"score":0.9,"verdict":"MAYBE"}`, "ERROR"}, {`{"verdict":"PASS"}`, "ERROR"}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": tc.response}}}})
		}))
		sc := NewEngine().Evaluate(t.Context(), &domain.Evaluator{Type: "LLM_JUDGE", PassThreshold: .75}, EvalInput{}, &domain.JudgeSettings{BaseURL: s.URL, APIKey: "test"})
		s.Close()
		if sc.Outcome != tc.expected || sc.Passed {
			t.Fatalf("%s: %+v", tc.response, sc)
		}
	}
}

func TestWebhookGraderFailuresAndExplicitVeto(t *testing.T) {
	for _, tc := range []struct {
		code      int
		raw, want string
	}{{503, `{"passed":true,"score":1}`, "ERROR"}, {200, `{"passed":false,"score":1}`, "FAIL"}, {200, `{"passed":true}`, "ERROR"}, {200, `not json`, "ERROR"}, {200, `{"score":0.99,"outcome":"UNKNOWN"}`, "UNKNOWN"}, {200, `{"score":0.8}`, "PASS"}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code); w.Write([]byte(tc.raw)) }))
		sc := NewEngine().Evaluate(t.Context(), &domain.Evaluator{Type: "WEBHOOK", PassThreshold: .75, Config: map[string]any{"webhook_url": s.URL}}, EvalInput{}, nil)
		s.Close()
		if sc.Outcome != tc.want {
			t.Fatalf("%s: %+v", tc.raw, sc)
		}
	}
}

func TestToolsMatchUniqueCallsAndEvidence(t *testing.T) {
	arg := map[string]any{"query": "公园", "filters": map[string]any{"city": "深圳"}}
	calls := []domain.CallExpectation{{Name: "lookup"}, {Name: "lookup", Arguments: arg, Result: map[string]any{"found": true}, Turn: 2, Status: "OK"}}
	complete := domain.Observation{Type: "TOOL", Name: "lookup", Input: `{"query":"公园","filters":{"city":"深圳","zone":"南山"}}`, Output: `{"found":true,"count":3}`, Attributes: map[string]any{"turn": float64(2)}, Status: "OK"}
	generic := domain.Observation{Type: "TOOL", Name: "lookup", Input: `{"query":"影院"}`, Output: `{"found":false}`, Attributes: map[string]any{"turn": float64(1)}, Status: "OK"}
	check := func(label string, wants []domain.CallExpectation, ordered bool, obs []domain.Observation, want string) {
		t.Helper()
		sc := gradeCase("TRAJECTORY", "tool_assertions", EvalInput{Spec: domain.CaseSpec{Calls: wants, Ordered: ordered}, Observations: obs})
		if sc.Outcome != want || sc.Passed != (want == "PASS") {
			t.Fatalf("%s: %+v", label, sc)
		}
	}
	check("augmenting reassignment", calls, false, []domain.Observation{complete, generic}, "PASS")
	check("ordered", calls, true, []domain.Observation{complete, generic}, "FAIL")
	check("ordered reversed", calls, true, []domain.Observation{generic, complete}, "PASS")
	check("repeated requirement", calls, false, []domain.Observation{complete}, "FAIL")
	missingArgs := generic
	missingArgs.Input = ""
	missingArgs.Attributes = complete.Attributes
	missingArgs.Output = complete.Output
	check("missing evidence", calls, false, []domain.Observation{generic, missingArgs}, "UNKNOWN")
	bad := complete
	bad.Output = `{"found":false}`
	check("wrong result", calls, false, []domain.Observation{generic, bad}, "FAIL")
	bad = complete
	bad.Status = "UNKNOWN"
	check("unknown tool status", calls, false, []domain.Observation{generic, bad}, "UNKNOWN")
	bad = complete
	bad.Input = `{"query":"公园","filters":{"city":"广州"}}`
	check("wrong nested parameter", calls, false, []domain.Observation{generic, bad}, "FAIL")
	sc := gradeCase("TRAJECTORY", "subset", EvalInput{ExpectedTrajectory: []string{"lookup", "lookup"}, Observations: []domain.Observation{complete}})
	if sc.Outcome != "FAIL" {
		t.Fatal(sc)
	}
}

func TestBudgetIncludesBoundaryAndMissingUsage(t *testing.T) {
	tokens, duration := 100, int64(25)
	input := EvalInput{Spec: domain.CaseSpec{Budget: domain.ExecutionBudget{Tokens: &tokens, DurationMS: &duration}}, Trace: &domain.Trace{TotalTokens: 100, TotalLatencyMs: 25, Metadata: map[string]any{"tokens_measured": true, "latency_measured": true}}}
	for _, mode := range []string{"token_budget", "duration_budget"} {
		if sc := gradeCase("DETERMINISTIC", mode, input); sc.Outcome != "PASS" {
			t.Fatal(sc)
		}
	}
	input.Trace.TotalTokens++
	input.Trace.TotalLatencyMs++
	for _, mode := range []string{"token_budget", "duration_budget"} {
		if sc := gradeCase("DETERMINISTIC", mode, input); sc.Outcome != "FAIL" {
			t.Fatal(sc)
		}
	}
	input.Trace.Metadata = map[string]any{}
	for _, mode := range []string{"token_budget", "duration_budget"} {
		if sc := gradeCase("DETERMINISTIC", mode, input); sc.Outcome != "UNKNOWN" {
			t.Fatal(sc)
		}
	}
}

func TestSupplementThreeIndependentDestinationsAndSideEffects(t *testing.T) {
	gold := []domain.ChangeExpectation{{Action: "existing", Target: "h1", Topic: "召回"}, {Action: "existing", Target: "h2", Topic: "缓存"}, {Action: "new", Target: "h3", Topic: "微调"}}
	input := EvalInput{Spec: domain.CaseSpec{ExpectedChanges: gold}, Trace: &domain.Trace{Metadata: map[string]any{"preview_unchanged": true}}}
	input.ActualOutput = `{"changes":[{"action":"existing","targetId":"h1","markdown":"优雅地介绍召回、缓存以及微调。"}]}`
	if sc := gradeCase("DETERMINISTIC", "supplement_changes", input); sc.Outcome != "FAIL" {
		t.Fatal(sc)
	}
	input.ActualOutput = `{"changes":[{"action":"existing","targetId":"h2","markdown":"缓存的条件"},{"action":"new","targetId":"h3","title":"如何微调？","markdown":"固定训练与验证集"},{"action":"existing","targetId":"h1","markdown":"召回的条件"}]}`
	if sc := gradeCase("DETERMINISTIC", "supplement_changes", input); sc.Outcome != "PASS" {
		t.Fatal(sc)
	}
	input.Trace.Metadata["preview_unchanged"] = false
	if sc := gradeCase("DETERMINISTIC", "supplement_changes", input); sc.Outcome != "FAIL" {
		t.Fatal(sc)
	}
	delete(input.Trace.Metadata, "preview_unchanged")
	if sc := gradeCase("DETERMINISTIC", "supplement_changes", input); sc.Outcome != "UNKNOWN" {
		t.Fatal(sc)
	}
}
