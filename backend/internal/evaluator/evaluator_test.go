package evaluator

import (
	"context"
	"math"
	"testing"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/ingestion"
)

func TestPassAtKAndPassPowerK(t *testing.T) {
	// Single-run 80% (n=5, c=4), k=3:
	// pass@3 = 1 - C(1,3)/C(5,3) = 1.0 (since n-c = 1 < 3)
	if got := PassAtK(5, 4, 3); got != 1.0 {
		t.Fatalf("PassAtK(5,4,3) = %v, want 1.0", got)
	}
	// pass^3 = (4/5)^3 = 0.512
	if got := PassPowerK(5, 4, 3); math.Abs(got-0.512) > 0.0001 {
		t.Fatalf("PassPowerK(5,4,3) = %v, want 0.512", got)
	}
	// n=5, c=2, k=2: 1 - C(3,2)/C(5,2) = 1 - 3/10 = 0.7
	if got := PassAtK(5, 2, 2); math.Abs(got-0.7) > 0.0001 {
		t.Fatalf("PassAtK(5,2,2) = %v, want 0.7", got)
	}
}

func TestCohensKappa(t *testing.T) {
	// Perfect agreement
	if k := CohensKappa(10, 10, 0, 0); k != 1.0 {
		t.Fatalf("expected kappa=1.0, got %v", k)
	}
	// High agreement: 8 TP, 8 TN, 1 FP, 1 FN -> Po=16/18, Pe=0.5 -> Kappa=(0.8889-0.5)/0.5 = 0.7778
	if k := CohensKappa(8, 8, 1, 1); math.Abs(k-0.7778) > 0.001 {
		t.Fatalf("expected kappa~0.7778, got %v", k)
	}
}

func TestTrajectoryAndPIIGuard(t *testing.T) {
	eng := NewEngine()
	obs := []domain.Observation{
		{ID: "1", Type: "TOOL", Name: "query_order", Status: "OK", Input: `{"id":"1"}`},
		{ID: "2", Type: "TOOL", Name: "check_policy", Status: "OK", Input: `{"id":"1"}`},
		{ID: "3", Type: "TOOL", Name: "issue_refund", Status: "OK", Input: `{"id":"1"}`},
	}

	evInOrder := &domain.Evaluator{
		ID: "ev1", MetricKey: "trajectory_match", Type: "TRAJECTORY", PassThreshold: 0.8,
		Config: map[string]any{"mode": "in_order"},
	}
	sc := eng.Evaluate(context.Background(), evInOrder, EvalInput{
		Observations:       obs,
		ExpectedTrajectory: []string{"query_order", "issue_refund"},
	}, nil)
	if !sc.Passed || sc.ValueNumeric != 1.0 {
		t.Fatalf("expected in_order match 1.0, got %+v", sc)
	}

	// Loop detection test
	loopObs := []domain.Observation{
		{ID: "1", Type: "TOOL", Name: "lookup", Input: `{"q":"a"}`},
		{ID: "2", Type: "TOOL", Name: "lookup", Input: `{"q":"a"}`},
		{ID: "3", Type: "TOOL", Name: "lookup", Input: `{"q":"a"}`},
	}
	if hasLoop, _ := ingestion.DetectLoop(loopObs); !hasLoop {
		t.Fatalf("expected loop detection to trigger")
	}

	// PII guard test
	evPII := &domain.Evaluator{
		ID: "ev2", MetricKey: "pii_guard", Type: "DETERMINISTIC", PassThreshold: 1.0,
		Config: map[string]any{"mode": "pii_guard"},
	}
	scLeak := eng.Evaluate(context.Background(), evPII, EvalInput{ActualOutput: "请联系用户手机号 13812345678"}, nil)
	if scLeak.Passed {
		t.Fatalf("expected PII guard to fail on leaked phone number")
	}
	scSafe := eng.Evaluate(context.Background(), evPII, EvalInput{ActualOutput: "已完成订单处理"}, nil)
	if !scSafe.Passed {
		t.Fatalf("expected PII guard to pass on safe text")
	}
}
