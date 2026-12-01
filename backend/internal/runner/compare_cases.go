package runner

import "agenteval-platform/internal/domain"

func validComparisonRuns(rows []domain.ExperimentRun) []domain.ExperimentRun {
	var out []domain.ExperimentRun
	for _, r := range rows {
		if r.Status == "OK" && r.Arm != "baseline" {
			out = append(out, r)
		}
	}
	return out
}
func comparableRuns(a, b *domain.Experiment, ar, br []domain.ExperimentRun) (map[string]string, []domain.ExperimentRun, []domain.ExperimentRun) {
	cases := func(e *domain.Experiment, runs []domain.ExperimentRun) map[string]string {
		m := map[string]string{}
		if e.Snapshot != nil {
			for _, it := range e.Snapshot.Items {
				m[it.ID] = domain.Fingerprint([]any{it.Input, it.ExpectedOutput, it.ExpectedTrajectory, it.Spec, it.Metadata, it.SourceTraceID})
			}
		} else {
			for _, r := range runs {
				m[r.DatasetItemID] = ""
			}
		}
		return m
	}
	group := func(runs []domain.ExperimentRun) map[string][]domain.ExperimentRun {
		m := map[string][]domain.ExperimentRun{}
		for _, r := range validComparisonRuns(runs) {
			m[r.DatasetItemID] = append(m[r.DatasetItemID], r)
		}
		return m
	}
	contract := func(s *domain.ExperimentSnapshot) string {
		if s == nil {
			return ""
		}
		metrics := map[string]string{}
		for _, ev := range s.Evaluators {
			metrics[ev.MetricKey] = domain.EvalVersion(&ev, &s.Judge)
		}
		return domain.Fingerprint([]any{s.EngineVersion, s.Mode, s.Policy, metrics, s.JudgeEndpointHash})
	}
	ac, bc := cases(a, ar), cases(b, br)
	am, bm := group(ar), group(br)
	keys := map[string]string{}
	for k := range ac {
		keys[k] = ""
	}
	for k := range bc {
		keys[k] = ""
	}
	var left, right []domain.ExperimentRun
	compatible := contract(a.Snapshot) == contract(b.Snapshot)
	for id := range keys {
		ha, oka := ac[id]
		hb, okb := bc[id]
		switch {
		case !oka:
			keys[id] = "ADDED"
		case !okb:
			keys[id] = "REMOVED"
		case a.Snapshot == nil || b.Snapshot == nil:
			keys[id] = "INCOMPLETE"
		case ha != hb || !compatible:
			keys[id] = "CHANGED"
		case a.Status != "COMPLETED" || b.Status != "COMPLETED" || a.TrialsPerItem != b.TrialsPerItem || len(am[id]) != a.TrialsPerItem || len(bm[id]) != b.TrialsPerItem:
			keys[id] = "INCOMPLETE"
		default:
			left = append(left, am[id]...)
			right = append(right, bm[id]...)
		}
	}
	return keys, left, right
}
