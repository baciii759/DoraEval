package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"agenteval-platform/internal/api"
	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/runner"
	"agenteval-platform/internal/seed"
	"agenteval-platform/internal/storage/sqlite"
)

type evalAPI struct {
	t       *testing.T
	handler http.Handler
}

func evaluationAPI(t *testing.T) evalAPI {
	t.Helper()
	db, err := sqlite.NewStore(filepath.Join(t.TempDir(), "flow.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = seed.EnsureDefaults(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	engine := evaluator.NewEngine()
	return evalAPI{t, api.NewServer(db, engine, runner.NewExperimentRunner(db, engine), "").Router()}
}

func (a evalAPI) call(method, path string, body any, code int, result any) []byte {
	a.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		a.t.Fatal(err)
	}
	r := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	if w.Code != code {
		a.t.Fatalf("%s %s: expected %d, got %d %s", method, path, code, w.Code, w.Body.String())
	}
	if result != nil {
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			a.t.Fatal(err)
		}
	}
	return w.Body.Bytes()
}

// A real target sees only the input plus the available Skill catalog. The gold
// labels and expected answers stay in the evaluation service.
func TestSkillExperimentFrozenPairsAndReplay(t *testing.T) {
	a := evaluationAPI(t)
	const oldKey = "fixture-secret-key"
	var targetCalls atomic.Int32
	targetStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+oldKey {
			t.Error("missing target authorization")
		}
		var input struct {
			Input string `json:"input"`
			Skill struct {
				Arm       string              `json:"arm"`
				Available []domain.SkillAsset `json:"available_skills"`
			} `json:"skill_eval"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			http.Error(w, "invalid", 400)
			return
		}
		candidate := input.Skill.Arm == "candidate"
		if candidate && (len(input.Skill.Available) != 1 || input.Skill.Available[0].SkillMD != "# Frozen instructions") {
			t.Error("candidate did not receive frozen skill")
		}
		if !candidate && (input.Skill.Arm != "baseline" || len(input.Skill.Available) != 0) {
			t.Error("control received unexpected skill")
		}
		uses := []string{}
		output := "plain"
		if input.Input == "document task" {
			output = "ungrouped"
			if candidate {
				uses = append(uses, "classify")
				output = "grouped"
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"output": output, "selected_skills": uses, "input_tokens": 10, "output_tokens": 5, "cost_usd": 0})
	}))
	defer targetStub.Close()
	var skill domain.SkillAsset
	a.call("POST", "/skills", map[string]any{"name": "Classify", "slug": "classify", "skill_md": "# Frozen instructions"}, 201, &skill)
	var ds domain.Dataset
	a.call("POST", "/datasets", map[string]any{"name": "gold", "version": "v1"}, 201, &ds)
	itemsPath := "/datasets/" + ds.ID + "/items"
	var positive domain.DatasetItem
	a.call("POST", itemsPath, map[string]any{"input": "document task", "expected_output": "grouped", "spec": map[string]any{"should_trigger": true}}, 201, &positive)
	a.call("POST", itemsPath, map[string]any{"input": "unrelated", "expected_output": "plain", "spec": map[string]any{"should_trigger": false}}, 201, nil)
	var ev domain.Evaluator
	a.call("POST", "/evaluators", map[string]any{"name": "Exact", "metric_key": "quality", "type": "DETERMINISTIC", "config": map[string]any{"mode": "exact_match"}}, 201, &ev)
	var target domain.AgentTarget
	a.call("POST", "/targets", map[string]any{"name": "fixture", "type": "HTTP_WEBHOOK", "system_prompt": "first prompt", "prompt_version": "v1", "endpoint_url": targetStub.URL, "config": map[string]any{"api_key": oldKey}}, 201, &target)
	var exp domain.Experiment
	a.call("POST", "/experiments", map[string]any{"name": "paired", "mode": "skill_pair", "skill_id": skill.ID, "dataset_id": ds.ID, "target_id": target.ID, "evaluator_ids": []string{ev.ID}, "policy": map[string]any{"required": []string{"quality"}, "min_coverage": 1}}, 201, &exp)
	if exp.SnapshotHash == "" || exp.TotalRuns != 4 {
		t.Fatalf("missing frozen pairs: %+v", exp)
	}
	experimentPath := "/experiments/" + exp.ID
	var snapshot domain.ExperimentSnapshot
	oldSnapshot := a.call("GET", experimentPath+"/snapshot", nil, 200, &snapshot)
	if bytes.Contains(oldSnapshot, []byte(oldKey)) || bytes.Contains(oldSnapshot, []byte(targetStub.URL)) {
		t.Fatal("snapshot exposed a credential or private target URL")
	}
	if snapshot.Target.SystemPrompt != "first prompt" || snapshot.Skill == nil || snapshot.Skill.SkillMD != "# Frozen instructions" {
		t.Fatal("snapshot lost target or skill")
	}
	positive.ExpectedOutput = "new gold"
	a.call("PUT", itemsPath+"/"+positive.ID, positive, 200, nil)
	target.SystemPrompt = "changed prompt"
	target.PromptVersion = "v2"
	a.call("PUT", "/targets/"+target.ID, target, 200, nil)
	skill.SkillMD = "# New instructions"
	a.call("PUT", "/skills/"+skill.ID, skill, 200, nil)
	if fresh := a.call("GET", experimentPath+"/snapshot", nil, 200, nil); !bytes.Equal(fresh, oldSnapshot) {
		t.Fatal("edits changed an existing snapshot")
	}
	var completed domain.Experiment
	a.call("POST", experimentPath+"/run?sync=true", nil, 200, &completed)
	report := completed.Summary.SkillReport
	if targetCalls.Load() != 4 || completed.Status != "COMPLETED" || report == nil || report.PlannedPairs != 2 || report.ValidPairs != 2 || report.TP != 1 || report.TN != 1 || report.FP != 0 || report.FN != 0 || report.Improvements != 1 || report.Regressions != 0 || report.PassRateDelta == nil || *report.PassRateDelta != 0.5 {
		t.Fatalf("calls %d: %+v", targetCalls.Load(), report)
	}
	var gate domain.GateCheckResult
	a.call("POST", experimentPath+"/gate-check", map[string]any{"rules": []domain.GateRule{{Metric: "skill_f1", Operator: ">=", Value: 1}, {Metric: "skill_regressions", Operator: "<=", Value: 0}}}, 200, &gate)
	if !gate.Passed {
		t.Fatalf("expected measured gate to pass: %+v", gate)
	}
	a.call("POST", experimentPath+"/gate-check", map[string]any{"rules": []domain.GateRule{{Metric: "unmeasured_metric", Operator: "<=", Value: 1}}}, 200, &gate)
	if gate.Passed || gate.Results[0].Actual != nil || gate.Results[0].Reason == "" {
		t.Fatalf("missing metric passed gate: %+v", gate)
	}
	var runs struct {
		Items []domain.ExperimentRun `json:"items"`
	}
	a.call("GET", experimentPath+"/runs", nil, 200, &runs)
	// Promote the failed control output without supplying a corrected answer.
	var recorded domain.ExperimentRun
	for _, run := range runs.Items {
		if run.DatasetItemID == positive.ID && run.Arm == "baseline" {
			recorded = run
		}
	}
	if recorded.Passed || recorded.TraceID == "" {
		t.Fatal("missing failed baseline")
	}
	var reviewSet domain.Dataset
	a.call("POST", "/datasets", map[string]any{"name": "review"}, 201, &reviewSet)
	var promoted struct {
		Item domain.DatasetItem `json:"item"`
	}
	a.call("POST", "/traces/"+recorded.TraceID+"/promote", map[string]any{"dataset_id": reviewSet.ID}, 200, &promoted)
	if promoted.Item.Spec.Review != "pending" || promoted.Item.ExpectedOutput != "" || promoted.Item.SourceTraceID != recorded.TraceID {
		t.Fatalf("unreviewed output became gold: %+v", promoted.Item)
	}
	replay := func() (domain.Experiment, []domain.ExperimentRun) {
		var e domain.Experiment
		a.call("POST", "/experiments", map[string]any{"name": "regrade", "mode": "replay", "dataset_id": reviewSet.ID, "evaluator_ids": []string{ev.ID}}, 201, &e)
		a.call("POST", "/experiments/"+e.ID+"/run?sync=true", nil, 200, &e)
		a.call("GET", "/experiments/"+e.ID+"/runs", nil, 200, &runs)
		return e, runs.Items
	}
	before, skipped := replay()
	if before.Summary.ValidRuns != 0 || before.Summary.UnknownRuns != 1 || len(skipped) != 1 || skipped[0].TraceID != "" {
		t.Fatal("pending reference was scored")
	}
	promoted.Item.ExpectedOutput = "grouped"
	promoted.Item.Spec.Review = "approved"
	a.call("PUT", "/datasets/"+reviewSet.ID+"/items/"+promoted.Item.ID, promoted.Item, 200, nil)
	after, graded := replay()
	if len(graded) != 1 || graded[0].Passed || graded[0].TraceID != recorded.TraceID || !strings.Contains(graded[0].ActualOutput, "ungrouped") || after.Summary.ValidRuns != 1 || targetCalls.Load() != 4 {
		t.Fatalf("regrade did not use the original trace: %+v", graded)
	}
}
