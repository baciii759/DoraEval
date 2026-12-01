package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"agenteval-platform/internal/domain"
)

func TestMultiTurnSkillArmsUseSeparateSessionsAndNeverSendGold(t *testing.T) {
	sk := &domain.SkillAsset{ID: "skill-guided", Slug: "guide", SkillMD: "candidate-only-content", Resources: map[string]string{"guide.txt": "candidate-only-resource"}}
	gold := true
	item := domain.DatasetItem{ID: "case", Input: "first question", ExpectedOutput: "hidden-answer", Metadata: map[string]any{"reference": "hidden-metadata", "target_input": map[string]any{"fixture": "public"}}, Spec: domain.CaseSpec{Turns: []string{"question two"}, ShouldTrigger: &gold}}
	sessions := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Input     string
			Messages  []turnMessage
			SessionID string `json:"session_id"`
			Turn      int
			Metadata  map[string]string
			Variant   struct {
				SkillID   string `json:"skill_id"`
				Arm       string
				Available []domain.SkillAsset `json:"available_skills"`
			} `json:"skill_eval"`
		}
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Error(err)
			return
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Error(err)
			return
		}
		if strings.Contains(string(raw), "hidden-") || strings.Contains(string(raw), "should_trigger") || payload.Metadata["fixture"] != "public" {
			t.Error("unexpected evaluation-side fields")
		}
		if payload.Turn == 2 && (!reflect.DeepEqual(payload.Messages, []turnMessage{{"user", "first question"}, {"assistant", "actual first answer"}, {"user", "question two"}}) || sessions[payload.Variant.Arm] != payload.SessionID) {
			t.Error("turn did not continue the actual preceding conversation")
		}
		if payload.Turn == 1 {
			sessions[payload.Variant.Arm] = payload.SessionID
		}
		used := []string{}
		if payload.Variant.Arm == "baseline" {
			if payload.Variant.Available == nil || len(payload.Variant.Available) > 0 || payload.Variant.SkillID != sk.ID || strings.Contains(string(raw), "candidate-only") {
				t.Error("baseline was given candidate skill information")
			}
		} else {
			if len(payload.Variant.Available) != 1 || payload.Variant.Available[0].SkillMD != sk.SkillMD || payload.Variant.Available[0].Resources["guide.txt"] != "candidate-only-resource" {
				t.Error("candidate bundle missing snapshot")
			}
			if payload.Turn == 2 {
				used = []string{sk.Slug}
			}
		}
		response := map[string]any{"output": "actual first answer", "input_tokens": 4, "output_tokens": 3, "cost_usd": 0, "selected_skills": used}
		if payload.Turn == 2 {
			response["output"] = "actual final answer"
			response["preview_unchanged"] = true
			response["tools"] = []any{map[string]any{"name": "read", "arguments": map[string]any{"doc": "B"}, "result": map[string]any{"exists": true}, "status": "OK"}}
		}
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	target := &domain.AgentTarget{ID: "target", Type: "HTTP_WEBHOOK", EndpointURL: server.URL}
	for _, arm := range []string{"baseline", "candidate"} {
		got := ExecuteCase(t.Context(), "proj", target, item, 1, arm, sk)
		if got.Trace.Status != "OK" || got.Trace.Output != "actual final answer" || got.Trace.TotalTokens != 14 || got.Trace.Metadata["preview_unchanged"] != true || !got.Evidence.CostMeasured || !got.Evidence.TokensMeasured || got.Evidence.Triggered == nil || *got.Evidence.Triggered != (arm == "candidate") {
			t.Fatalf("execution %s: %v %+v", arm, got.Trace, got.Evidence)
		}
		last := got.Observations[len(got.Observations)-1]
		if last.Name != "read" || last.Attributes["turn"] != 2 || last.Status != "OK" || last.Input != `{"doc":"B"}` || last.Output != `{"exists":true}` {
			t.Fatalf("tool observation: %+v", last)
		}
	}
	if sessions["baseline"] == "" || sessions["baseline"] == sessions["candidate"] {
		t.Fatal("arms shared an agent session")
	}
}

func TestAbsentSelectionOrUsageIsNotMeasuredZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Turn int }
		json.NewDecoder(r.Body).Decode(&req)
		if req.Turn == 1 {
			json.NewEncoder(w).Encode(map[string]any{"output": "one", "input_tokens": 0, "output_tokens": 0, "selected_skills": []any{}, "preview_unchanged": false})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"output": "two", "preview_unchanged": true})
	}))
	defer srv.Close()
	item := domain.DatasetItem{ID: "a", Input: "one", Spec: domain.CaseSpec{Turns: []string{"two"}}}
	target := &domain.AgentTarget{ID: "t", Type: "HTTP_WEBHOOK", EndpointURL: srv.URL}
	got := ExecuteCase(t.Context(), "p", target, item, 1, "candidate", &domain.SkillAsset{Slug: "topic", ID: "sk"})
	if got.Trace.Status != "OK" || got.Evidence.Triggered != nil || got.Evidence.TokensMeasured || got.Evidence.CostMeasured || got.Trace.Metadata["preview_unchanged"] != false {
		t.Fatalf("missing evidence: %+v / %v", got.Evidence, got.Trace.Metadata)
	}
	item.Spec.Turns = nil
	got = ExecuteCase(t.Context(), "p", target, item, 1, "candidate", &domain.SkillAsset{Slug: "topic", ID: "sk"})
	if !got.Evidence.TokensMeasured || got.Trace.TotalTokens != 0 || got.Evidence.Triggered == nil || *got.Evidence.Triggered {
		t.Fatal("explicit zero or empty selection lost")
	}
}

func TestOpenAIMultiturnUsesObservedMessages(t *testing.T) {
	var transcripts [][]turnMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Error(r.URL)
		}
		var req struct{ Messages []turnMessage }
		json.NewDecoder(r.Body).Decode(&req)
		transcripts = append(transcripts, req.Messages)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "real reply"}}}, "usage": map[string]any{"prompt_tokens": 2, "completion_tokens": 1}})
	}))
	defer srv.Close()
	r := ExecuteTarget(context.Background(), "p", &domain.AgentTarget{Type: "OPENAI_COMPATIBLE", EndpointURL: srv.URL, SystemPrompt: "system"}, domain.DatasetItem{Input: "q1", ExpectedOutput: "do not expose", Spec: domain.CaseSpec{Turns: []string{"q2"}}}, 3)
	if len(transcripts) != 2 || !reflect.DeepEqual(transcripts[1], []turnMessage{{"system", "system"}, {"user", "q1"}, {"assistant", "real reply"}, {"user", "q2"}}) || !r.Evidence.TokensMeasured || r.Trace.TotalTokens != 6 {
		t.Fatal(transcripts, r.Trace)
	}
}

func TestSkillReportPairedValidityAndTriggerMatrix(t *testing.T) {
	boolean := func(v bool) *bool { return &v }
	run := func(id, arm, status string, expected, trigger *bool, pass bool, tokens int) domain.ExperimentRun {
		return domain.ExperimentRun{DatasetItemID: id, TrialIndex: 1, Arm: arm, Status: status, Passed: pass, Tokens: tokens, LatencyMs: 5, Evidence: &domain.SkillEvidence{SkillID: "s", ShouldTrigger: expected, Triggered: trigger, TokensMeasured: true, LatencyMeasured: true}}
	}
	runs := []domain.ExperimentRun{}
	for i, cs := range []struct {
		id        string
		want, use *bool
		status    string
		bp, cp    bool
	}{
		{"tp", boolean(true), boolean(true), "OK", false, true}, {"tn", boolean(false), boolean(false), "OK", true, true}, {"fp", boolean(false), boolean(true), "OK", true, false}, {"fn", boolean(true), boolean(false), "EVAL_ERROR", false, false}, {"unknown", boolean(true), nil, "OK", true, true},
	} {
		b := run(cs.id, "baseline", "OK", cs.want, boolean(false), cs.bp, 2)
		c := run(cs.id, "candidate", cs.status, cs.want, cs.use, cs.cp, 4)
		if i == 0 {
			b.Evidence.TokensMeasured = false
		}
		runs = append(runs, b, c)
	}
	r := BuildSkillReport(runs, 6)
	if r.ValidPairs != 3 || r.TriggerUnknown != 2 || r.TP != 1 || r.FP != 1 || r.FN != 1 || r.TN != 1 || *r.PairCoverage != 0.5 || *r.Recall != 0.5 || *r.F1 != 0.5 || r.Improvements != 1 || r.Regressions != 1 || *r.PassRateDelta != 0 || r.TokenPairs != 2 || *r.MeanTokenDelta != 2 {
		t.Fatalf("report: %+v", r)
	}
	got := BuildSkillReport([]domain.ExperimentRun{run("1", "candidate", "OK", boolean(false), boolean(false), false, 0)}, 1)
	if got.MeanTokenDelta != nil || got.PassRateDelta != nil || got.Precision != nil || got.Recall != nil || got.ValidPairs != 0 || got.FalsePositiveRate == nil || *got.FalsePositiveRate != 0 {
		t.Fatalf("unscored metrics: %+v", got)
	}
}

func TestSkillReportKeepsUnlabelledTasksAndRejectsContaminatedBaselines(t *testing.T) {
	yes, no := true, false
	runs := []domain.ExperimentRun{}
	for _, id := range []string{"clean-unlabelled", "baseline-used", "baseline-unknown", "invalid-baseline-score", "invalid-candidate-score"} {
		b := domain.ExperimentRun{DatasetItemID: id, TrialIndex: 1, Arm: "baseline", Status: "OK", Evidence: &domain.SkillEvidence{SkillID: "test", Triggered: &no}}
		c := domain.ExperimentRun{DatasetItemID: id, TrialIndex: 1, Arm: "candidate", Status: "OK", Passed: true, Evidence: &domain.SkillEvidence{SkillID: "test", ShouldTrigger: &yes, Triggered: &yes}}
		switch id {
		case "clean-unlabelled":
			c.Evidence.ShouldTrigger = nil
		case "baseline-used":
			b.Evidence.Triggered = &yes
		case "baseline-unknown":
			b.Evidence.Triggered = nil
		case "invalid-baseline-score":
			b.Status = "UNKNOWN"
		case "invalid-candidate-score":
			c.Status = "EVAL_ERROR"
		}
		runs = append(runs, b, c)
	}
	report := BuildSkillReport(runs, 5)
	if report.ValidPairs != 1 || report.Improvements != 1 || report.TriggerUnknown != 1 || report.TriggerKnown != 4 || report.PassRateDelta == nil || *report.PassRateDelta != 1 {
		t.Fatalf("incorrect paired denominators: %+v", report)
	}
}
