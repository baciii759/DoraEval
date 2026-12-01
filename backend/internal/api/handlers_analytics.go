package api

import (
	"net/http"
	"sort"
	"strings"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleEvaluatorCalibration(c *gin.Context) {
	ev, err := s.repo.GetEvaluator(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evaluator not found"})
		return
	}
	scores, err := s.repo.ListAllScores(c.Request.Context(), ev.ProjectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	judgeConfig, err := s.repo.GetJudgeSettings(c.Request.Context())
	if err != nil && strings.EqualFold(ev.Type, "LLM_JUDGE") {
		c.JSON(500, gin.H{"error": "无法读取裁判配置"})
		return
	}
	version := domain.EvalVersion(ev, judgeConfig)
	humanByTrace, judgeByTrace := calibrationPairs(scores, ev.ID, version)

	var matrix domain.ConfusionMatrix
	disagreements := []domain.DisagreementCase{}
	for tid, hSc := range humanByTrace {
		jSc, ok := judgeByTrace[tid]
		if !ok || !hSc.Valid() || !jSc.Valid() {
			continue
		}
		switch {
		case hSc.Passed && jSc.Passed:
			matrix.TruePositive++
		case !hSc.Passed && !jSc.Passed:
			matrix.TrueNegative++
		case !hSc.Passed && jSc.Passed:
			matrix.FalsePositive++
		case hSc.Passed && !jSc.Passed:
			matrix.FalseNegative++
		}
		if hSc.Passed != jSc.Passed {
			trName := tid
			if tr, err := s.repo.GetTrace(c.Request.Context(), tid); err == nil {
				trName = tr.Name
			}
			disagreements = append(disagreements, domain.DisagreementCase{
				TraceID:     tid,
				TraceName:   trName,
				HumanPassed: hSc.Passed,
				JudgePassed: jSc.Passed,
				HumanScore:  hSc.ValueNumeric,
				JudgeScore:  jSc.ValueNumeric,
				JudgeReason: jSc.Reasoning,
				HumanNotes:  hSc.Reasoning,
			})
		}
	}

	total := matrix.TruePositive + matrix.TrueNegative + matrix.FalsePositive + matrix.FalseNegative
	agreeRate := 0.0
	if total > 0 {
		agreeRate = evaluator.Round4(float64(matrix.TruePositive+matrix.TrueNegative) / float64(total))
	}
	kappa := evaluator.CohensKappa(matrix.TruePositive, matrix.TrueNegative, matrix.FalsePositive, matrix.FalseNegative)
	positives := matrix.TruePositive + matrix.FalseNegative
	negatives := matrix.TrueNegative + matrix.FalsePositive
	status := calibrationStatus(positives, negatives, kappa, agreeRate)
	c.JSON(http.StatusOK, struct {
		domain.CalibrationReport
		EvaluatorVersion string `json:"evaluator_version"`
		PositiveCount    int    `json:"positive_count"`
		NegativeCount    int    `json:"negative_count"`
		MinimumPerClass  int    `json:"minimum_per_class"`
	}{EvaluatorVersion: version, PositiveCount: positives, NegativeCount: negatives, MinimumPerClass: minCalibrationPerClass, CalibrationReport: domain.CalibrationReport{
		EvaluatorID:   ev.ID,
		EvaluatorName: ev.Name,
		MetricKey:     ev.MetricKey,
		SampleCount:   total,
		AgreementRate: agreeRate,
		CohensKappa:   kappa,
		Status:        status,
		Matrix:        matrix,
		Disagreements: disagreements,
	}})
}

const minCalibrationPerClass = 10

func calibrationStatus(positive, negative int, kappa, agreement float64) string {
	if positive < minCalibrationPerClass || negative < minCalibrationPerClass {
		return "INSUFFICIENT_DATA"
	}
	if kappa >= 0.75 && agreement >= 0.85 {
		return "CALIBRATED"
	}
	return "NEEDS_TUNING"
}

// A trace can be rated several times. Pair the most recent reference and the
// most recent judgement of this exact evaluator revision, even if unknown.
func calibrationPairs(scores []domain.Score, id, version string) (map[string]domain.Score, map[string]domain.Score) {
	human, judge := map[string]domain.Score{}, map[string]domain.Score{}
	for _, score := range scores {
		if score.TraceID == "" || score.EvaluatorID != id || score.EvaluatorVersion != version {
			continue
		}
		dest := judge
		if score.Source == "HUMAN" {
			dest = human
		}
		old, exists := dest[score.TraceID]
		if !exists || score.CreatedAt.After(old.CreatedAt) || score.CreatedAt.Equal(old.CreatedAt) && score.ID > old.ID {
			dest[score.TraceID] = score
		}
	}
	return human, judge
}

func (s *Server) handleAnalyticsOverview(c *gin.Context) {
	pid := s.projectID(c)
	traces, total, err := s.repo.ListTraces(c.Request.Context(), domain.TraceFilter{ProjectID: pid, Limit: 500})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	exps, _ := s.repo.ListExperiments(c.Request.Context(), pid)
	rules, _ := s.repo.ListOnlineRules(c.Request.Context(), pid)

	var latVals []float64
	var totalTokens, errCount, loopCount, successTraces int
	var totalCost float64

	metricSums := map[string]float64{}
	metricCnts := map[string]int{}

	type agentAgg struct {
		count, okCnt int
		latSum       float64
		costSum      float64
	}
	byAgent := map[string]*agentAgg{}

	for _, tr := range traces {
		latVals = append(latVals, float64(tr.TotalLatencyMs))
		totalTokens += tr.TotalTokens
		totalCost += tr.TotalCostUSD
		if tr.Status == "ERROR" {
			errCount++
		}
		if tr.HasLoop {
			loopCount++
		}
		if tr.Status == "OK" && !tr.HasLoop {
			successTraces++
		}
		agName := tr.AgentVersion
		if agName == "" {
			agName = tr.Name
		}
		ag, ok := byAgent[agName]
		if !ok {
			ag = &agentAgg{}
			byAgent[agName] = ag
		}
		ag.count++
		if tr.Status == "OK" && !tr.HasLoop {
			ag.okCnt++
		}
		ag.latSum += float64(tr.TotalLatencyMs)
		ag.costSum += tr.TotalCostUSD

		for _, sc := range tr.Scores {
			if sc.Source == "HUMAN" || !sc.Valid() {
				continue
			}
			metricSums[sc.Name] += sc.ValueNumeric
			metricCnts[sc.Name]++
		}
	}

	radar := map[string]float64{
		"task_completion":   0,
		"trajectory_match":  0,
		"tool_selection_f1": 0,
		"faithfulness":      0,
		"policy_compliance": 0,
		"step_efficiency":   0,
	}
	for k, cnt := range metricCnts {
		if _, ok := radar[k]; ok && cnt > 0 {
			radar[k] = evaluator.Round4(metricSums[k] / float64(cnt))
		}
	}

	latestPowerK := 0.0
	for _, e := range exps {
		if e.Status == "COMPLETED" && e.Summary.PassPowerK > latestPowerK {
			latestPowerK = e.Summary.PassPowerK
		}
	}
	if latestPowerK == 0 && total > 0 {
		rate := float64(successTraces) / float64(total)
		latestPowerK = evaluator.Round4(rate * rate * rate)
	}

	cpst := 0.0
	if successTraces > 0 {
		cpst = evaluator.Round4(totalCost / float64(successTraces))
	}

	leaderboard := []domain.LeaderboardRow{}
	for name, ag := range byAgent {
		comp := 0.0
		if ag.count > 0 {
			comp = evaluator.Round4(float64(ag.okCnt) / float64(ag.count))
		}
		p3 := evaluator.Round4(comp * comp * comp)
		// Prefer exact experiment pass_power_k if exists for this target
		for _, e := range exps {
			if e.TargetName == name && e.Status == "COMPLETED" && e.Summary.PassPowerK > 0 {
				p3 = e.Summary.PassPowerK
				break
			}
		}
		st := "HEALTHY"
		if comp < 0.80 {
			st = "ALERT"
		}
		leaderboard = append(leaderboard, domain.LeaderboardRow{
			AgentVersion:   name,
			TraceCount:     ag.count,
			CompletionRate: comp,
			PassPower3:     p3,
			AvgLatencyMs:   evaluator.Round4(ag.latSum / float64(ag.count)),
			AvgCostUSD:     evaluator.Round4(ag.costSum / float64(ag.count)),
			Status:         st,
		})
	}
	sort.Slice(leaderboard, func(i, j int) bool {
		return leaderboard[i].CompletionRate > leaderboard[j].CompletionRate
	})

	alertCnt := loopCount
	for _, r := range rules {
		alertCnt += r.AlertCount
	}

	c.JSON(http.StatusOK, domain.OverviewMetrics{
		TotalTraces:       total,
		ErrorTraces:       errCount,
		LoopTraces:        loopCount,
		AvgTaskCompletion: radar["task_completion"],
		LatestPassPowerK:  latestPowerK,
		P50LatencyMs:      evaluator.Percentile(latVals, 50),
		P95LatencyMs:      evaluator.Percentile(latVals, 95),
		TotalTokens:       totalTokens,
		TotalCostUSD:      evaluator.Round4(totalCost),
		CPSTUSD:           cpst,
		RadarMetrics:      radar,
		ModelLeaderboard:  leaderboard,
		ActiveAlertCount:  alertCnt,
	})
}

func (s *Server) handleAnalyticsTrends(c *gin.Context) {
	pid := s.projectID(c)
	traces, _, _ := s.repo.ListTraces(c.Request.Context(), domain.TraceFilter{ProjectID: pid, Limit: 500})
	if len(traces) == 0 {
		c.JSON(http.StatusOK, gin.H{"items": []domain.TrendPoint{}})
		return
	}
	type dayAgg struct {
		count   int
		qSum    float64
		qCnt    int
		latSum  float64
		costSum float64
	}
	byDay := map[string]*dayAgg{}
	var days []string
	for _, tr := range traces {
		day := tr.StartedAt.Format("01-02")
		ag, ok := byDay[day]
		if !ok {
			ag = &dayAgg{}
			byDay[day] = ag
			days = append(days, day)
		}
		ag.count++
		ag.latSum += float64(tr.TotalLatencyMs)
		ag.costSum += tr.TotalCostUSD
		for _, sc := range tr.Scores {
			if sc.Name == "task_completion" && sc.Source != "HUMAN" && sc.Valid() {
				ag.qSum += sc.ValueNumeric
				ag.qCnt++
			}
		}
	}
	sort.Strings(days)
	points := make([]domain.TrendPoint, 0, len(days))
	for _, day := range days {
		ag := byDay[day]
		avgQ := 0.0
		if ag.qCnt > 0 {
			avgQ = evaluator.Round4(ag.qSum / float64(ag.qCnt))
		}
		points = append(points, domain.TrendPoint{
			Label:        day,
			TraceCount:   ag.count,
			AvgQuality:   avgQ,
			AvgLatencyMs: evaluator.Round4(ag.latSum / float64(ag.count)),
			TotalCostUSD: evaluator.Round4(ag.costSum),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": points})
}

func (s *Server) handleAnalyticsPareto(c *gin.Context) {
	exps, _ := s.repo.ListExperiments(c.Request.Context(), s.projectID(c))
	pts := []domain.ParetoPoint{}
	for _, e := range exps {
		if e.Status != "COMPLETED" {
			continue
		}
		q := e.Summary.MetricAverages["task_completion"]
		if q == 0 {
			q = e.Summary.PassAt1
		}
		pts = append(pts, domain.ParetoPoint{
			Name:         e.Name,
			AgentVersion: e.TargetName,
			QualityScore: q,
			AvgCostUSD:   e.Summary.CPSTUSD,
			AvgLatencyMs: e.Summary.AvgLatencyMs,
			PassPowerK:   e.Summary.PassPowerK,
			RunCount:     e.CompletedRuns,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": pts})
}

func (s *Server) handleAnalyticsFailureModes(c *gin.Context) {
	traces, _, _ := s.repo.ListTraces(c.Request.Context(), domain.TraceFilter{ProjectID: s.projectID(c), Limit: 500})
	counts := map[string]int{
		"tool_loop":        0,
		"hallucination":    0,
		"tool_error":       0,
		"policy_conflict":  0,
		"step_inefficient": 0,
	}
	totalFails := 0
	for _, tr := range traces {
		if tr.HasLoop {
			counts["tool_loop"]++
			totalFails++
		} else if tr.Status == "ERROR" {
			counts["tool_error"]++
			totalFails++
		}
		for _, sc := range tr.Scores {
			if sc.Passed || sc.Source == "HUMAN" || !sc.Valid() {
				continue
			}
			switch sc.Name {
			case "faithfulness":
				counts["hallucination"]++
				totalFails++
			case "policy_compliance", "pii_guard":
				counts["policy_conflict"]++
				totalFails++
			case "step_efficiency":
				counts["step_inefficient"]++
				totalFails++
			}
		}
	}
	labels := map[string]string{
		"tool_loop":        "工具调用死循环 (Loop)",
		"hallucination":    "上下文幻觉 (Hallucination)",
		"tool_error":       "工具参数/接口报错",
		"policy_conflict":  "策略/PII 安全违规",
		"step_inefficient": "轨迹冗余/步数低效",
	}
	order := []string{"tool_loop", "hallucination", "tool_error", "policy_conflict", "step_inefficient"}
	stats := make([]domain.FailureModeStat, 0, len(order))
	for _, k := range order {
		pct := 0.0
		if totalFails > 0 {
			pct = evaluator.Round4(float64(counts[k]) / float64(totalFails) * 100)
		}
		stats = append(stats, domain.FailureModeStat{
			Mode: k, Label: labels[k], Count: counts[k], Percentage: pct,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": stats, "total_failures": totalFails})
}
