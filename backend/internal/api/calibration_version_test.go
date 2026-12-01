package api

import (
	"testing"
	"time"

	"agenteval-platform/internal/domain"
)

func TestCalibrationRevisionAndLatestReference(t *testing.T) {
	first := domain.Score{TraceID: "t", EvaluatorID: "e", EvaluatorVersion: "v", Name: "metric", Source: "HUMAN", Outcome: "FAIL", CreatedAt: time.Unix(1, 0)}
	second := first
	second.CreatedAt = time.Unix(2, 0)
	second.Outcome = "PASS"
	good := first
	good.Source = "ONLINE"
	good.Outcome = "PASS"
	unrated := good
	unrated.CreatedAt = second.CreatedAt
	unrated.Outcome = "UNKNOWN"
	old := good
	old.TraceID = "else"
	old.EvaluatorVersion = "previous"
	other := good
	other.TraceID = "different"
	other.EvaluatorID = "same-key-other-id"
	h, j := calibrationPairs([]domain.Score{second, old, unrated, other, good, first}, "e", "v")
	if len(h) != 1 || len(j) != 1 || h["t"].Outcome != "PASS" || j["t"].Valid() {
		t.Fatal(h, j)
	}
	if calibrationStatus(30, 0, 1, 1) != "INSUFFICIENT_DATA" || calibrationStatus(9, 10, 1, 1) != "INSUFFICIENT_DATA" || calibrationStatus(10, 10, .80, .90) != "CALIBRATED" || calibrationStatus(10, 10, .30, .90) != "NEEDS_TUNING" {
		t.Fatal("calibration evidence or threshold incorrect")
	}
}
