package runner

import (
	"agenteval-platform/internal/domain"
)

// MeasurementEvidence reads recorded availability flags. A positive measurement
// in an older trace is still usable; an unmarked zero cannot prove measurement.
func MeasurementEvidence(trace domain.Trace) *domain.SkillEvidence {
	measured := func(key string, legacy bool) bool {
		value, present := trace.Metadata[key].(bool)
		if present {
			return value
		}
		return legacy
	}
	return &domain.SkillEvidence{
		TokensMeasured:  measured("tokens_measured", trace.TotalTokens > 0),
		LatencyMeasured: measured("latency_measured", trace.TotalLatencyMs > 0),
		CostMeasured:    measured("cost_measured", trace.TotalCostUSD > 0),
	}
}

type skillPair struct {
	baseline, candidate *domain.ExperimentRun
	ambiguous           bool
}

func scoredRun(r *domain.ExperimentRun) bool {
	return r.Status == "OK" || r.Status == "PASS" || r.Status == "FAIL"
}

func quotient(sum float64, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := sum / float64(n)
	return &v
}

func BuildSkillReport(runs []domain.ExperimentRun, plannedPairs int) *domain.SkillReport {
	type key struct {
		item  string
		trial int
	}
	pairs := map[key]*skillPair{}
	for i := range runs {
		r := &runs[i]
		if r.Arm != "candidate" && r.Arm != "baseline" {
			continue
		}
		k := key{r.DatasetItemID, r.TrialIndex}
		p := pairs[k]
		if p == nil {
			p = &skillPair{}
			pairs[k] = p
		}
		if r.Arm == "baseline" {
			if p.baseline != nil {
				p.ambiguous = true
			}
			p.baseline = r
		} else {
			if p.candidate != nil {
				p.ambiguous = true
			}
			p.candidate = r
		}
	}
	report := &domain.SkillReport{PlannedPairs: plannedPairs}
	var baselinePassed, candidatePassed int
	var tokens, latency float64
	for _, p := range pairs {
		if p.ambiguous {
			continue
		}
		base, cand := p.baseline, p.candidate
		if cand == nil || cand.Evidence == nil {
			continue
		}
		observed := cand.Evidence
		if cand.Status != "EXEC_ERROR" && cand.Status != "ERROR" && observed.ShouldTrigger != nil && observed.Triggered != nil {
			report.TriggerKnown++
			switch {
			case *observed.ShouldTrigger && *observed.Triggered:
				report.TP++
			case *observed.ShouldTrigger:
				report.FN++
			case *observed.Triggered:
				report.FP++
			default:
				report.TN++
			}
		}
		if base == nil || base.Evidence == nil || !scoredRun(base) || !scoredRun(cand) {
			continue
		}
		control := base.Evidence
		if control.SkillID == "" || control.SkillID != observed.SkillID || control.Triggered == nil || *control.Triggered || observed.Triggered == nil {
			continue
		}
		report.ValidPairs++
		if base.Passed {
			baselinePassed++
		}
		if cand.Passed {
			candidatePassed++
		}
		if base.Passed && !cand.Passed {
			report.Regressions++
		}
		if !base.Passed && cand.Passed {
			report.Improvements++
		}
		if control.TokensMeasured && observed.TokensMeasured {
			report.TokenPairs++
			tokens += float64(cand.Tokens) - float64(base.Tokens)
		}
		if control.LatencyMeasured && observed.LatencyMeasured {
			report.LatencyPairs++
			latency += float64(cand.LatencyMs) - float64(base.LatencyMs)
		}
	}
	report.TriggerUnknown = max(0, plannedPairs-report.TriggerKnown)
	report.PairCoverage = quotient(float64(report.ValidPairs), plannedPairs)
	report.Accuracy = quotient(float64(report.TP+report.TN), report.TriggerKnown)
	report.Precision = quotient(float64(report.TP), report.TP+report.FP)
	report.Recall = quotient(float64(report.TP), report.TP+report.FN)
	report.F1 = quotient(float64(2*report.TP), 2*report.TP+report.FP+report.FN)
	report.FalsePositiveRate = quotient(float64(report.FP), report.FP+report.TN)
	report.BaselinePassRate = quotient(float64(baselinePassed), report.ValidPairs)
	report.CandidatePassRate = quotient(float64(candidatePassed), report.ValidPairs)
	report.PassRateDelta = quotient(float64(candidatePassed-baselinePassed), report.ValidPairs)
	report.MeanTokenDelta = quotient(tokens, report.TokenPairs)
	report.MeanLatencyDeltaMS = quotient(latency, report.LatencyPairs)
	return report
}
