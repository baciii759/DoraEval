package runner

import (
	"agenteval-platform/internal/domain"
	"fmt"
)

func measuredMetric(s domain.ExperimentSummary, name string) (float64, bool) {
	switch name {
	case "coverage":
		return s.Coverage, s.ValidRuns+s.UnknownRuns+s.ErrorRuns > 0
	case "effective_pass_rate":
		return s.EffectivePassRate, s.ValidRuns > 0
	case "pass_at_1":
		return s.PassAt1, s.ValidRuns > 0
	case "pass_at_k":
		return s.PassAtK, s.CompleteGroups > 0
	case "pass_power_k":
		return s.PassPowerK, s.CompleteGroups > 0
	case "avg_latency_ms":
		return s.AvgLatencyMs, s.LatencySamples > 0
	case "p95_latency_ms":
		return s.P95LatencyMs, s.LatencySamples > 0
	case "cpst_usd":
		return s.CPSTUSD, s.SuccessCount > 0 && s.CostSamples == s.ValidRuns+s.ErrorRuns+s.UnknownRuns
	}
	if p := s.SkillReport; p != nil {
		var metric *float64
		switch name {
		case "skill_pair_coverage":
			metric = p.PairCoverage
		case "skill_trigger_coverage":
			if p.PlannedPairs > 0 {
				return float64(p.TriggerKnown) / float64(p.PlannedPairs), true
			}
			return 0, false
		case "skill_f1":
			metric = p.F1
		case "skill_precision":
			metric = p.Precision
		case "skill_recall":
			metric = p.Recall
		case "skill_false_positive_rate":
			metric = p.FalsePositiveRate
		case "skill_pass_rate_delta":
			metric = p.PassRateDelta
		case "skill_regressions":
			return float64(p.Regressions), p.ValidPairs > 0
		}
		if metric != nil {
			return *metric, true
		}
	}
	v, ok := s.MetricAverages[name]
	return v, ok
}

func EvaluateGate(exp *domain.Experiment, rules []domain.GateRule) domain.GateCheckResult {
	if exp.Snapshot != nil {
		minimum := 1.0
		if exp.Snapshot.Policy.MinCoverage != nil {
			minimum = *exp.Snapshot.Policy.MinCoverage
		}
		rules = append(append([]domain.GateRule(nil), rules...), domain.GateRule{Metric: "coverage", Operator: ">=", Value: minimum})
		if exp.Snapshot.Mode == "skill_pair" {
			if gatesOnTrigger(rules) {
				rules = append(rules, domain.GateRule{Metric: "skill_trigger_coverage", Operator: ">=", Value: minimum})
			}

			rules = append(rules, domain.GateRule{Metric: "skill_pair_coverage", Operator: ">=", Value: minimum})
		}
	}
	res := domain.GateCheckResult{ExperimentID: exp.ID, Passed: len(rules) > 0 && exp.Status == "COMPLETED"}
	for _, rule := range rules {
		row := domain.GateRuleResult{Rule: rule}
		actual, ok := measuredMetric(exp.Summary, rule.Metric)
		switch {
		case exp.Status != "COMPLETED":
			row.Reason = "实验未完成"
		case !ok:
			row.Reason = "缺少有效测量"
		default:
			row.Actual = &actual
			switch rule.Operator {
			case ">=":
				row.Passed = actual >= rule.Value
			case ">":
				row.Passed = actual > rule.Value
			case "<=":
				row.Passed = actual <= rule.Value
			case "<":
				row.Passed = actual < rule.Value
			default:
				row.Reason = "未知的比较运算符"
			}
		}
		res.Passed = res.Passed && row.Passed
		res.Results = append(res.Results, row)
	}
	if res.Passed {
		res.Summary = fmt.Sprintf("%d 项门禁全部通过", len(rules))
	} else {
		res.Summary = "门禁未通过，请检查未达标或缺少测量的指标"
	}
	return res
}

func gatesOnTrigger(rules []domain.GateRule) bool {
	for _, r := range rules {
		switch r.Metric {
		case "skill_f1", "skill_precision", "skill_recall", "skill_false_positive_rate":
			return true
		}
	}
	return false
}
