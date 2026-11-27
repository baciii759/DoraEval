package runner

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"github.com/google/uuid"
)

type SSEEvent struct {
	ExperimentID  string                   `json:"experiment_id"`
	Status        string                   `json:"status"`
	CompletedRuns int                      `json:"completed_runs"`
	TotalRuns     int                      `json:"total_runs"`
	Summary       domain.ExperimentSummary `json:"summary"`
	Message       string                   `json:"message"`
}

type ExperimentRunner struct {
	repo   domain.Repository
	engine *evaluator.Engine

	mu          sync.RWMutex
	subscribers map[string][]chan SSEEvent
}

func NewExperimentRunner(repo domain.Repository, engine *evaluator.Engine) *ExperimentRunner {
	return &ExperimentRunner{
		repo:        repo,
		engine:      engine,
		subscribers: map[string][]chan SSEEvent{},
	}
}

func (r *ExperimentRunner) Subscribe(expID string) (chan SSEEvent, func()) {
	ch := make(chan SSEEvent, 16)
	r.mu.Lock()
	r.subscribers[expID] = append(r.subscribers[expID], ch)
	r.mu.Unlock()
	unsub := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		list := r.subscribers[expID]
		for i, c := range list {
			if c == ch {
				r.subscribers[expID] = append(list[:i], list[i+1:]...)
				break
			}
		}
		close(ch)
	}
	return ch, unsub
}

func (r *ExperimentRunner) publish(ev SSEEvent) {
	r.mu.RLock()
	subs := append([]chan SSEEvent(nil), r.subscribers[ev.ExperimentID]...)
	r.mu.RUnlock()
	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// StartAsync launches the experiment in a background goroutine with real-time SSE progress updates.
func (r *ExperimentRunner) StartAsync(expID string) {
	go func() {
		_ = r.RunSync(context.Background(), expID, true)
	}()
}

// RunSync executes every (DatasetItem x Trial) synchronously or with slight pacing for live SSE UI animation.
func (r *ExperimentRunner) RunSync(ctx context.Context, expID string, paceForUI bool) error {
	exp, err := r.repo.GetExperiment(ctx, expID)
	if err != nil {
		return err
	}
	items, err := r.repo.ListDatasetItems(ctx, exp.DatasetID)
	if err != nil {
		return err
	}
	target, err := r.repo.GetTarget(ctx, exp.TargetID)
	if err != nil {
		return err
	}
	judgeCfg, _ := r.repo.GetJudgeSettings(ctx)

	var evaluators []*domain.Evaluator
	for _, eid := range exp.EvaluatorIDs {
		if ev, err := r.repo.GetEvaluator(ctx, eid); err == nil {
			evaluators = append(evaluators, ev)
		}
	}
	if len(evaluators) == 0 {
		allEvs, _ := r.repo.ListEvaluators(ctx, exp.ProjectID)
		for i := range allEvs {
			if allEvs[i].Enabled {
				evaluators = append(evaluators, &allEvs[i])
			}
		}
	}

	trials := exp.TrialsPerItem
	if trials <= 0 {
		trials = 1
	}
	exp.Status = "RUNNING"
	exp.TotalRuns = len(items) * trials
	exp.CompletedRuns = 0
	_ = r.repo.UpdateExperiment(ctx, exp)
	r.publish(SSEEvent{
		ExperimentID: exp.ID, Status: "RUNNING", CompletedRuns: 0, TotalRuns: exp.TotalRuns,
		Message: "竹蜻蜓启动！开始并发执行多 Trial Agent 测评...",
	})

	var allRuns []domain.ExperimentRun
	var allScores []domain.Score

	for _, item := range items {
		for trial := 1; trial <= trials; trial++ {
			if paceForUI {
				time.Sleep(120 * time.Millisecond)
			}
			execRes := ExecuteTarget(ctx, exp.ProjectID, target, item, trial)
			_ = r.repo.SaveTrace(ctx, &execRes.Trace)
			_ = r.repo.SaveObservations(ctx, execRes.Observations)

			runID := "run_" + uuid.NewString()[:10]
			var runScores []domain.Score
			passVotes := 0
			for _, ev := range evaluators {
				sc := r.engine.Evaluate(ctx, ev, evaluator.EvalInput{
					ProjectID:          exp.ProjectID,
					Trace:              &execRes.Trace,
					Observations:       execRes.Observations,
					Input:              item.Input,
					ActualOutput:       execRes.Trace.Output,
					ExpectedOutput:     item.ExpectedOutput,
					ExpectedTrajectory: item.ExpectedTrajectory,
					ExperimentID:       exp.ID,
					ExperimentRunID:    runID,
				}, judgeCfg)
				_ = r.repo.SaveScore(ctx, &sc)
				runScores = append(runScores, sc)
				allScores = append(allScores, sc)
				if sc.Passed {
					passVotes++
				}
			}

			runPassed := execRes.Trace.Status == "OK" && !execRes.Trace.HasLoop
			if len(runScores) > 0 {
				// Require at least 70% of evaluators to pass and task_completion (if present) to pass
				runPassed = runPassed && (float64(passVotes)/float64(len(runScores)) >= 0.7)
				for _, sc := range runScores {
					if sc.Name == "task_completion" && !sc.Passed {
						runPassed = false
					}
				}
			}

			run := domain.ExperimentRun{
				ID:             runID,
				ExperimentID:   exp.ID,
				DatasetItemID:  item.ID,
				TrialIndex:     trial,
				TraceID:        execRes.Trace.ID,
				Input:          item.Input,
				ExpectedOutput: item.ExpectedOutput,
				ActualOutput:   execRes.Trace.Output,
				Status:         execRes.Trace.Status,
				Passed:         runPassed,
				LatencyMs:      execRes.Trace.TotalLatencyMs,
				CostUSD:        execRes.Trace.TotalCostUSD,
				Tokens:         execRes.Trace.TotalTokens,
				Scores:         runScores,
				CreatedAt:      time.Now().UTC(),
			}
			_ = r.repo.SaveExperimentRun(ctx, &run)
			allRuns = append(allRuns, run)

			exp.CompletedRuns++
			exp.Summary = ComputeExperimentSummary(allRuns, allScores, trials)
			_ = r.repo.UpdateExperiment(ctx, exp)
			r.publish(SSEEvent{
				ExperimentID:  exp.ID,
				Status:        "RUNNING",
				CompletedRuns: exp.CompletedRuns,
				TotalRuns:     exp.TotalRuns,
				Summary:       exp.Summary,
				Message:       fmt.Sprintf("已完成 %d/%d 次 Trial (最新 pass^%d=%.1f%%)", exp.CompletedRuns, exp.TotalRuns, trials, exp.Summary.PassPowerK*100),
			})
		}
	}

	now := time.Now().UTC()
	exp.Status = "COMPLETED"
	exp.CompletedAt = &now
	exp.Summary = ComputeExperimentSummary(allRuns, allScores, trials)
	_ = r.repo.UpdateExperiment(ctx, exp)

	r.publish(SSEEvent{
		ExperimentID:  exp.ID,
		Status:        "COMPLETED",
		CompletedRuns: exp.CompletedRuns,
		TotalRuns:     exp.TotalRuns,
		Summary:       exp.Summary,
		Message:       "测评全部完成！奖励一个黄金铜锣烧！",
	})
	return nil
}

func ComputeExperimentSummary(runs []domain.ExperimentRun, scores []domain.Score, trials int) domain.ExperimentSummary {
	sum := domain.ExperimentSummary{
		TrialsPerItem:  trials,
		MetricAverages: map[string]float64{},
		PassRates:      map[string]float64{},
	}
	if len(runs) == 0 {
		return sum
	}
	type itemAgg struct{ n, c int }
	byItem := map[string]*itemAgg{}
	var latencies []float64
	var totalLat float64
	for _, r := range runs {
		ag, ok := byItem[r.DatasetItemID]
		if !ok {
			ag = &itemAgg{}
			byItem[r.DatasetItemID] = ag
		}
		ag.n++
		if r.Passed {
			ag.c++
			sum.SuccessCount++
		}
		latencies = append(latencies, float64(r.LatencyMs))
		totalLat += float64(r.LatencyMs)
		sum.TotalTokens += r.Tokens
		sum.TotalCostUSD += r.CostUSD
	}
	sum.TotalItems = len(byItem)
	var sumPass1, sumPassK, sumPowerK float64
	for _, ag := range byItem {
		k := trials
		if k > ag.n {
			k = ag.n
		}
		sumPass1 += evaluator.PassAtK(ag.n, ag.c, 1)
		sumPassK += evaluator.PassAtK(ag.n, ag.c, k)
		sumPowerK += evaluator.PassPowerK(ag.n, ag.c, k)
	}
	if len(byItem) > 0 {
		sum.PassAt1 = evaluator.Round4(sumPass1 / float64(len(byItem)))
		sum.PassAtK = evaluator.Round4(sumPassK / float64(len(byItem)))
		sum.PassPowerK = evaluator.Round4(sumPowerK / float64(len(byItem)))
	}
	sum.AvgLatencyMs = evaluator.Round4(totalLat / float64(len(runs)))
	sum.P95LatencyMs = evaluator.Percentile(latencies, 95)
	sum.TotalCostUSD = evaluator.Round4(sum.TotalCostUSD)
	if sum.SuccessCount > 0 {
		sum.CPSTUSD = evaluator.Round4(sum.TotalCostUSD / float64(sum.SuccessCount))
	} else {
		sum.CPSTUSD = sum.TotalCostUSD
	}

	metricSum := map[string]float64{}
	metricCnt := map[string]int{}
	metricPass := map[string]int{}
	for _, sc := range scores {
		metricSum[sc.Name] += sc.ValueNumeric
		metricCnt[sc.Name]++
		if sc.Passed {
			metricPass[sc.Name]++
		}
	}
	for k, c := range metricCnt {
		sum.MetricAverages[k] = evaluator.Round4(metricSum[k] / float64(c))
		sum.PassRates[k] = evaluator.Round4(float64(metricPass[k]) / float64(c))
	}
	return sum
}

// CompareExperiments builds the Braintrust-style side-by-side Diff matrix between Baseline and Candidate runs.
func (r *ExperimentRunner) CompareExperiments(ctx context.Context, baseID, candID string) (*domain.ExperimentCompareResult, error) {
	baseExp, err := r.repo.GetExperiment(ctx, baseID)
	if err != nil {
		return nil, err
	}
	candExp, err := r.repo.GetExperiment(ctx, candID)
	if err != nil {
		return nil, err
	}
	baseRuns, _ := r.repo.ListExperimentRuns(ctx, baseID)
	candRuns, _ := r.repo.ListExperimentRuns(ctx, candID)

	// Build Metric Deltas
	metricKeys := map[string]bool{}
	for k := range baseExp.Summary.MetricAverages {
		metricKeys[k] = true
	}
	for k := range candExp.Summary.MetricAverages {
		metricKeys[k] = true
	}
	var sortedKeys []string
	for k := range metricKeys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Strings(sortedKeys)

	var deltas []domain.MetricDelta
	addDelta := func(name string, bv, cv float64, lowerIsBetter bool) {
		d := evaluator.Round4(cv - bv)
		status := "UNCHANGED"
		if math.Abs(d) >= 0.005 {
			if (!lowerIsBetter && d > 0) || (lowerIsBetter && d < 0) {
				status = "IMPROVED"
			} else {
				status = "REGRESSED"
			}
		}
		deltas = append(deltas, domain.MetricDelta{
			Metric: name, Baseline: evaluator.Round4(bv), Candidate: evaluator.Round4(cv), Delta: d, Status: status,
		})
	}
	addDelta("pass_at_1", baseExp.Summary.PassAt1, candExp.Summary.PassAt1, false)
	addDelta("pass_power_k", baseExp.Summary.PassPowerK, candExp.Summary.PassPowerK, false)
	for _, k := range sortedKeys {
		addDelta(k, baseExp.Summary.MetricAverages[k], candExp.Summary.MetricAverages[k], false)
	}
	addDelta("avg_latency_ms", baseExp.Summary.AvgLatencyMs, candExp.Summary.AvgLatencyMs, true)
	addDelta("cpst_usd", baseExp.Summary.CPSTUSD, candExp.Summary.CPSTUSD, true)

	// Aggregate runs by dataset_item_id
	groupRuns := func(runs []domain.ExperimentRun) map[string][]domain.ExperimentRun {
		m := map[string][]domain.ExperimentRun{}
		for _, rn := range runs {
			m[rn.DatasetItemID] = append(m[rn.DatasetItemID], rn)
		}
		return m
	}
	bMap := groupRuns(baseRuns)
	cMap := groupRuns(candRuns)

	allItemIDs := map[string]bool{}
	for k := range bMap {
		allItemIDs[k] = true
	}
	for k := range cMap {
		allItemIDs[k] = true
	}
	var sortedItemIDs []string
	for k := range allItemIDs {
		sortedItemIDs = append(sortedItemIDs, k)
	}
	sort.Strings(sortedItemIDs)

	res := &domain.ExperimentCompareResult{
		Baseline:     *baseExp,
		Candidate:    *candExp,
		MetricDeltas: deltas,
		ItemDiffs:    []domain.ItemDiff{},
	}

	avgItemScores := func(runs []domain.ExperimentRun) (map[string]float64, float64, int64, float64, string, string) {
		sums := map[string]float64{}
		cnts := map[string]int{}
		passed := 0
		var lat int64
		var cost float64
		var sampleOut, sampleTrace string
		for _, rn := range runs {
			if rn.Passed {
				passed++
			}
			lat += rn.LatencyMs
			cost += rn.CostUSD
			sampleOut = rn.ActualOutput
			sampleTrace = rn.TraceID
			for _, sc := range rn.Scores {
				sums[sc.Name] += sc.ValueNumeric
				cnts[sc.Name]++
			}
		}
		avgs := map[string]float64{}
		for k, c := range cnts {
			avgs[k] = evaluator.Round4(sums[k] / float64(c))
		}
		if len(runs) == 0 {
			return avgs, 0, 0, 0, "", ""
		}
		return avgs, evaluator.Round4(float64(passed) / float64(len(runs))), lat / int64(len(runs)), evaluator.Round4(cost / float64(len(runs))), sampleOut, sampleTrace
	}

	for _, itemID := range sortedItemIDs {
		brs := bMap[itemID]
		crs := cMap[itemID]
		bScores, bRate, bLat, bCost, bOut, bTrace := avgItemScores(brs)
		cScores, cRate, cLat, cCost, cOut, cTrace := avgItemScores(crs)
		var inputText, expOut string
		if len(brs) > 0 {
			inputText, expOut = brs[0].Input, brs[0].ExpectedOutput
		} else if len(crs) > 0 {
			inputText, expOut = crs[0].Input, crs[0].ExpectedOutput
		}
		diffStatus := "UNCHANGED"
		if cRate-bRate >= 0.1 {
			diffStatus = "IMPROVED"
			res.ImprovedCount++
		} else if bRate-cRate >= 0.1 {
			diffStatus = "REGRESSED"
			res.RegressedCount++
		} else {
			res.UnchangedCount++
		}
		res.ItemDiffs = append(res.ItemDiffs, domain.ItemDiff{
			DatasetItemID:      itemID,
			InputPreview:       inputText,
			ExpectedOutput:     expOut,
			DiffStatus:         diffStatus,
			BaselinePassed:     bRate >= 0.66,
			CandidatePassed:    cRate >= 0.66,
			BaselineOutput:     bOut,
			CandidateOutput:    cOut,
			BaselineLatencyMs:  bLat,
			CandidateLatencyMs: cLat,
			BaselineCostUSD:    bCost,
			CandidateCostUSD:   cCost,
			BaselineScores:     bScores,
			CandidateScores:    cScores,
			BaselineTraceID:    bTrace,
			CandidateTraceID:   cTrace,
			BaselinePassRate:   bRate,
			CandidatePassRate:  cRate,
		})
	}
	return res, nil
}

// EvaluateGate checks CI/CD release gate thresholds against an experiment's summary.
func EvaluateGate(exp *domain.Experiment, rules []domain.GateRule) domain.GateCheckResult {
	res := domain.GateCheckResult{
		ExperimentID: exp.ID,
		Passed:       true,
	}
	for _, rule := range rules {
		var actual float64
		switch rule.Metric {
		case "pass_at_1":
			actual = exp.Summary.PassAt1
		case "pass_at_k":
			actual = exp.Summary.PassAtK
		case "pass_power_k":
			actual = exp.Summary.PassPowerK
		case "avg_latency_ms":
			actual = exp.Summary.AvgLatencyMs
		case "p95_latency_ms":
			actual = exp.Summary.P95LatencyMs
		case "cpst_usd":
			actual = exp.Summary.CPSTUSD
		default:
			actual = exp.Summary.MetricAverages[rule.Metric]
		}
		ok := false
		switch rule.Operator {
		case ">=":
			ok = actual >= rule.Value
		case ">":
			ok = actual > rule.Value
		case "<=":
			ok = actual <= rule.Value
		case "<":
			ok = actual < rule.Value
		default:
			ok = actual >= rule.Value
		}
		if !ok {
			res.Passed = false
		}
		res.Results = append(res.Results, domain.GateRuleResult{Rule: rule, Actual: evaluator.Round4(actual), Passed: ok})
	}
	if res.Passed {
		res.Summary = fmt.Sprintf("CI Gate PASSED (%d/%d 项门禁指标全部达标，允许发布)", len(res.Results), len(res.Results))
	} else {
		failed := 0
		for _, r := range res.Results {
			if !r.Passed {
				failed++
			}
		}
		res.Summary = fmt.Sprintf("CI Gate BLOCKED (%d/%d 项指标未达门槛，已拦截上线)", failed, len(res.Results))
	}
	return res
}

// ApplyOnlineEvalRules evaluates newly ingested production traces against matching online rules.
func (r *ExperimentRunner) ApplyOnlineEvalRules(ctx context.Context, trace *domain.Trace, obs []domain.Observation) []domain.Score {
	rules, err := r.repo.ListOnlineRules(ctx, trace.ProjectID)
	if err != nil {
		return nil
	}
	judgeCfg, _ := r.repo.GetJudgeSettings(ctx)
	var created []domain.Score
	for i := range rules {
		rule := &rules[i]
		if !rule.Enabled {
			continue
		}
		if rule.FilterAgentVersion != "" && rule.FilterAgentVersion != trace.AgentVersion {
			continue
		}
		if rule.FilterStatus != "" && rule.FilterStatus != trace.Status {
			continue
		}
		if rule.SampleRate < 1.0 && rand.Float64() > rule.SampleRate {
			continue
		}
		now := time.Now().UTC()
		rule.HitCount++
		rule.LastTriggeredAt = &now
		alerted := false
		for _, eid := range rule.EvaluatorIDs {
			ev, err := r.repo.GetEvaluator(ctx, eid)
			if err != nil {
				continue
			}
			sc := r.engine.Evaluate(ctx, ev, evaluator.EvalInput{
				ProjectID:    trace.ProjectID,
				Trace:        trace,
				Observations: obs,
				Source:       "ONLINE",
			}, judgeCfg)
			_ = r.repo.SaveScore(ctx, &sc)
			created = append(created, sc)
			if sc.ValueNumeric < rule.AlertThreshold || !sc.Passed {
				alerted = true
			}
		}
		if alerted {
			rule.AlertCount++
		}
		_ = r.repo.UpdateOnlineRule(ctx, rule)
	}
	return created
}
