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
	defer r.mu.RUnlock()
	subs := r.subscribers[ev.ExperimentID]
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
func (r *ExperimentRunner) RunSync(ctx context.Context, expID string, paceForUI bool) (runErr error) {
	exp, err := r.repo.GetExperiment(ctx, expID)
	if err != nil {
		return err
	}
	if exp.Status == "COMPLETED" {
		return nil
	}
	if exp.Snapshot != nil && exp.SnapshotHash != domain.Fingerprint(exp.Snapshot) {
		return fmt.Errorf("实验快照校验失败")
	}
	if exp.Snapshot == nil {
		return fmt.Errorf("历史实验缺少冻结快照，请新建实验")
	}
	ok, err := r.repo.ClaimExperiment(ctx, expID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("实验已开始或结束")
	}
	defer func() {
		if runErr != nil {
			exp.Status = "FAILED"
			stopped := time.Now().UTC()
			exp.CompletedAt = &stopped
			_ = r.repo.UpdateExperiment(context.WithoutCancel(ctx), exp)
			r.publish(SSEEvent{ExperimentID: expID, Status: exp.Status, TotalRuns: exp.TotalRuns, CompletedRuns: exp.CompletedRuns, Summary: exp.Summary, Message: runErr.Error()})
		}
	}()
	target, judge, err := r.runtimeConfig(ctx, exp.Snapshot)
	if err != nil {
		return err
	}
	exp.Status = "RUNNING"
	var runs []domain.ExperimentRun
	var scores []domain.Score
	arms := []string{""}
	paired := exp.Snapshot.Mode == "skill_pair"
	if paired {
		arms = []string{"baseline", "candidate"}
	}
	for idx, it := range exp.Snapshot.Items {
		for trial := 1; trial <= exp.TrialsPerItem; trial++ {
			for i := range arms {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				arm := arms[(i+idx+trial-1)%len(arms)]
				run, err := r.runTrial(ctx, exp, it, trial, arm, &target, &judge)
				if err != nil {
					return err
				}
				runs = append(runs, run)
				scores = append(scores, run.Scores...)
				exp.CompletedRuns++
				exp.Summary = experimentSummary(runs, scores, exp.TrialsPerItem, exp.TotalRuns, paired)
				if err := r.repo.UpdateExperiment(ctx, exp); err != nil {
					return err
				}
				r.publish(SSEEvent{ExperimentID: expID, Status: exp.Status, TotalRuns: exp.TotalRuns, CompletedRuns: exp.CompletedRuns, Summary: exp.Summary, Message: fmt.Sprintf("已运行 %d/%d", exp.CompletedRuns, exp.TotalRuns)})
			}
		}
	}
	now := time.Now().UTC()
	exp.Status = "COMPLETED"
	exp.CompletedAt = &now
	if err := r.repo.UpdateExperiment(ctx, exp); err != nil {
		return err
	}
	r.publish(SSEEvent{ExperimentID: expID, Status: exp.Status, TotalRuns: exp.TotalRuns, CompletedRuns: exp.CompletedRuns, Summary: exp.Summary, Message: "评测已完成"})
	return nil
}

func ComputeExperimentSummary(runs []domain.ExperimentRun, scores []domain.Score, trials int) domain.ExperimentSummary {
	return experimentSummary(runs, scores, trials, len(runs), false)
}

func experimentSummary(runs []domain.ExperimentRun, scores []domain.Score, trials, total int, paired bool) domain.ExperimentSummary {
	sum := domain.ExperimentSummary{
		TrialsPerItem:  trials,
		MetricAverages: map[string]float64{},
		PassRates:      map[string]float64{},
	}
	if paired {
		sum.SkillReport = BuildSkillReport(runs, total/2)
	}
	if len(runs) == 0 {
		return sum
	}
	type itemAgg struct{ n, c int }
	byItem := map[string]*itemAgg{}
	var latencies []float64
	var totalLat float64
	for _, r := range runs {
		group := r.DatasetItemID + "|" + r.Arm
		ag, ok := byItem[group]
		if !ok {
			ag = &itemAgg{}
			byItem[group] = ag
		}
		if r.Evidence != nil && r.Evidence.LatencyMeasured || r.Evidence == nil && r.LatencyMs > 0 {
			latencies = append(latencies, float64(r.LatencyMs))
			totalLat += float64(r.LatencyMs)
			sum.LatencySamples++
		}
		if r.Evidence != nil && r.Evidence.CostMeasured || r.Evidence == nil && r.CostUSD > 0 {
			sum.CostSamples++
		}
		sum.TotalTokens += r.Tokens
		sum.TotalCostUSD += r.CostUSD
		switch r.Status {
		case "UNKNOWN":
			sum.UnknownRuns++
			continue
		case "EXEC_ERROR", "EVAL_ERROR", "ERROR":
			sum.ErrorRuns++
			continue
		}
		sum.ValidRuns++
		ag.n++
		if r.Passed {
			ag.c++
			sum.SuccessCount++
		}

	}
	itemIDs := map[string]bool{}
	for _, run := range runs {
		itemIDs[run.DatasetItemID] = true
	}
	sum.TotalItems = len(itemIDs)
	if total > 0 {
		sum.Coverage = evaluator.Round4(float64(sum.ValidRuns) / float64(total))
	}
	if sum.ValidRuns > 0 {
		sum.EffectivePassRate = evaluator.Round4(float64(sum.SuccessCount) / float64(sum.ValidRuns))
	}
	validGroups := 0
	var sumPass1, sumPassK, sumPowerK float64
	for _, ag := range byItem {
		if ag.n == 0 {
			continue
		}
		validGroups++
		k := trials
		if k > ag.n {
			k = ag.n
		}
		sumPass1 += evaluator.PassAtK(ag.n, ag.c, 1)
		if ag.n >= trials {
			sum.CompleteGroups++
			sumPassK += evaluator.PassAtK(ag.n, ag.c, k)
			sumPowerK += evaluator.PassPowerK(ag.n, ag.c, k)
		}
	}
	if validGroups > 0 {
		sum.PassAt1 = evaluator.Round4(sumPass1 / float64(validGroups))
		if sum.CompleteGroups > 0 {
			sum.PassAtK = evaluator.Round4(sumPassK / float64(sum.CompleteGroups))
			sum.PassPowerK = evaluator.Round4(sumPowerK / float64(sum.CompleteGroups))
		}
	}
	if len(latencies) > 0 {
		sum.AvgLatencyMs = evaluator.Round4(totalLat / float64(len(latencies)))
	}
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
		if !sc.Valid() {
			continue
		}
		metricSum[sc.Name] += sc.ValueNumeric
		metricCnt[sc.Name]++
		if sc.Passed {
			metricPass[sc.Name]++
		}
	}
	sum.MetricCounts = metricCnt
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
	baseRuns, err := r.repo.ListExperimentRuns(ctx, baseID)
	if err != nil {
		return nil, err
	}
	candRuns, err := r.repo.ListExperimentRuns(ctx, candID)
	if err != nil {
		return nil, err
	}
	statuses, bCommon, cCommon := comparableRuns(baseExp, candExp, baseRuns, candRuns)
	var bs, cs []domain.Score
	for _, rn := range bCommon {
		bs = append(bs, rn.Scores...)
	}
	for _, rn := range cCommon {
		cs = append(cs, rn.Scores...)
	}
	bSummary := ComputeExperimentSummary(bCommon, bs, baseExp.TrialsPerItem)
	cSummary := ComputeExperimentSummary(cCommon, cs, candExp.TrialsPerItem)

	// Build Metric Deltas
	metricKeys := map[string]bool{}
	for k := range bSummary.MetricAverages {
		metricKeys[k] = true
	}
	for k := range cSummary.MetricAverages {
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
	for _, key := range append(sortedKeys, "pass_at_1", "pass_power_k", "avg_latency_ms", "cpst_usd") {
		bv, bok := measuredMetric(bSummary, key)
		cv, cok := measuredMetric(cSummary, key)
		if bok && cok {
			addDelta(key, bv, cv, key == "avg_latency_ms" || key == "cpst_usd")
		}
	}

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
	for id := range statuses {
		allItemIDs[id] = true
	}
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
				if !sc.Valid() {
					continue
				}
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
		if statuses[itemID] == "" {
			brs = validComparisonRuns(brs)
			crs = validComparisonRuns(crs)
		}
		bScores, bRate, bLat, bCost, bOut, bTrace := avgItemScores(brs)
		cScores, cRate, cLat, cCost, cOut, cTrace := avgItemScores(crs)
		var inputText, expOut string
		if len(brs) > 0 {
			inputText, expOut = brs[0].Input, brs[0].ExpectedOutput
		} else if len(crs) > 0 {
			inputText, expOut = crs[0].Input, crs[0].ExpectedOutput
		}
		diffStatus := "UNCHANGED"
		if status := statuses[itemID]; status != "" {
			diffStatus = status
		} else if cRate-bRate >= 0.1 {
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
