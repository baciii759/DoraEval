package runner

import (
	"agenteval-platform/internal/domain"
	"testing"
)

func TestCoverageAndFailClosedGate(t *testing.T) {
	runs := make([]domain.ExperimentRun, 100)
	for i := range runs {
		r := &runs[i]
		r.DatasetItemID = string(rune(100 + i))
		r.Status = "OK"
		r.Passed = i < 72
		if i >= 80 {
			r.Status = "UNKNOWN"
		}
		if i >= 96 {
			r.Status = "EVAL_ERROR"
		}
	}
	summary := ComputeExperimentSummary(runs, []domain.Score{{Name: "measured_zero", Passed: false, ValueNumeric: 0}, {Name: "not_measured", Outcome: "ERROR"}}, 1)
	if summary.ValidRuns != 80 || summary.Coverage != 0.8 || summary.EffectivePassRate != 0.9 || summary.UnknownRuns != 16 || summary.ErrorRuns != 4 {
		t.Fatal(summary)
	}
	exp := domain.Experiment{Status: "COMPLETED", Summary: summary}
	gate := EvaluateGate(&exp, []domain.GateRule{{Metric: "missing_cost", Operator: "<=", Value: 1}, {Metric: "measured_zero", Operator: "<=", Value: 0}, {Metric: "not_measured", Operator: "<=", Value: 1}})
	if gate.Passed || gate.Results[0].Actual != nil || !gate.Results[1].Passed || gate.Results[2].Passed {
		t.Fatal(gate)
	}
	exp.Snapshot = &domain.ExperimentSnapshot{}
	if EvaluateGate(&exp, []domain.GateRule{{Metric: "effective_pass_rate", Operator: ">=", Value: 0.85}}).Passed {
		t.Fatal("partial coverage allowed by default")
	}
}
func TestCasePolicyHardRulesAndUnknown(t *testing.T) {
	trace := &domain.Trace{Status: "OK"}
	policy := domain.EvalPolicy{Required: []string{"permission"}}
	scores := []domain.Score{{Name: "quality", Passed: true}, {Name: "permission", Outcome: "FAIL"}}
	status, pass := runVerdict(scores, policy, trace)
	if status != "OK" || pass {
		t.Fatal(status, pass)
	}
	scores[1].Outcome = "UNKNOWN"
	status, pass = runVerdict(scores, policy, trace)
	if status != "UNKNOWN" || pass {
		t.Fatal(status, pass)
	}
	w := 0.7
	policy = domain.EvalPolicy{Threshold: &w, Weights: map[string]float64{"quality": 4}}
	scores[1].Outcome = "FAIL"
	_, pass = runVerdict(scores, policy, trace)
	if !pass {
		t.Fatal("weights ignored")
	}
}
