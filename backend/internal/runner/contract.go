package runner

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"math"
	"sort"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
)

const contractVersion = "eval-2"

func (r *ExperimentRunner) Freeze(ctx context.Context, exp *domain.Experiment, mode, skillID string, policy domain.EvalPolicy) error {
	if mode == "" {
		mode = "execute"
	}
	if mode != "execute" && mode != "replay" && mode != "skill_pair" {
		return fmt.Errorf("未知的实验模式")
	}
	ds, err := r.repo.GetDataset(ctx, exp.DatasetID)
	if err != nil || ds.ProjectID != exp.ProjectID {
		return errors.New("数据集不存在")
	}
	items, err := r.repo.ListDatasetItems(ctx, ds.ID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return errors.New("数据集没有样本")
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	snap := &domain.ExperimentSnapshot{DatasetVersion: ds.Version, Items: items, Mode: mode, Policy: policy, EngineVersion: contractVersion}
	exp.DatasetName = ds.Name
	if mode == "replay" {
		exp.TrialsPerItem = 1
		exp.TargetName = "录制轨迹"
		exp.TargetID = ""
		snap.Recordings = map[string]domain.Trace{}
		for _, it := range items {
			if it.Spec.Review == "pending" {
				continue
			}
			if it.SourceTraceID == "" {
				return fmt.Errorf("样本 %s 没有关联的录制轨迹", it.ID)
			}
			trace, err := r.repo.GetTrace(ctx, it.SourceTraceID)
			if err != nil || trace.ProjectID != exp.ProjectID {
				return errors.New("无法读取样本对应的项目轨迹")
			}
			trace.Scores = nil
			snap.Recordings[it.ID] = *trace
		}
	} else {
		target, err := r.repo.GetTarget(ctx, exp.TargetID)
		if err != nil || target.ProjectID != exp.ProjectID {
			return errors.New("目标不存在")
		}
		snap.Target = *target
		snap.Target.Config = nil
		snap.TargetEndpointHash = domain.Fingerprint(target.EndpointURL)
		snap.Target.EndpointURL = ""
		exp.TargetName, exp.PromptVersion = target.Name, target.PromptVersion
	}
	if mode == "skill_pair" {
		if snap.Target.Type != "HTTP_WEBHOOK" {
			return errors.New("Skill 对照需要支持运行证据的 HTTP Webhook 目标")
		}
		skill, err := r.repo.GetSkill(ctx, skillID)
		if err != nil || skill.ProjectID != exp.ProjectID {
			return errors.New("Skill 不存在")
		}
		snap.Skill = skill
	}
	for _, it := range items {
		if err := it.Spec.Check(); err != nil {
			return fmt.Errorf("样本 %s: %w", it.ID, err)
		}
	}
	judge, err := r.repo.GetJudgeSettings(ctx)
	if err != nil {
		return err
	}
	if judge != nil {
		snap.Judge = *judge
		snap.Judge.APIKey = ""
		snap.JudgeEndpointHash = domain.Fingerprint(judge.BaseURL)
		snap.Judge.BaseURL = ""
	}
	ids := exp.EvaluatorIDs
	if len(ids) == 0 {
		evs, err := r.repo.ListEvaluators(ctx, exp.ProjectID)
		if err != nil {
			return err
		}
		for _, ev := range evs {
			if ev.Enabled {
				ids = append(ids, ev.ID)
			}
		}
	}
	if len(ids) == 0 {
		return errors.New("请至少选择一个评测器")
	}
	keys := map[string]bool{}
	for _, id := range ids {
		ev, err := r.repo.GetEvaluator(ctx, id)
		if err != nil || ev.ProjectID != exp.ProjectID {
			return fmt.Errorf("评测器 %s 不可用", id)
		}
		if keys[ev.MetricKey] {
			return fmt.Errorf("所选评测器的指标名重复：%s", ev.MetricKey)
		}
		keys[ev.MetricKey] = true
		snap.Evaluators = append(snap.Evaluators, *ev)
	}
	exp.EvaluatorIDs = ids
	if policy.Required == nil && keys["task_completion"] {
		snap.Policy.Required = []string{"task_completion"}
	}
	for _, key := range snap.Policy.Required {
		if !keys[key] {
			return fmt.Errorf("必过项 %s 未被选中", key)
		}
	}
	for key, w := range policy.Weights {
		if !keys[key] || math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
			return fmt.Errorf("指标 %s 权重无效", key)
		}
	}
	for _, v := range []*float64{policy.Threshold, policy.MinCoverage} {
		if v != nil && (*v < 0 || *v > 1 || math.IsNaN(*v)) {
			return errors.New("阈值必须在 0 到 1 之间")
		}
	}
	exp.Snapshot = snap
	exp.SnapshotHash = domain.Fingerprint(snap)
	exp.TotalRuns = len(items) * exp.TrialsPerItem
	if mode == "skill_pair" {
		exp.TotalRuns *= 2
	}
	return nil
}

// Restore credentials only for the exact destination captured at creation.
func (r *ExperimentRunner) runtimeConfig(ctx context.Context, snap *domain.ExperimentSnapshot) (domain.AgentTarget, domain.JudgeSettings, error) {
	target, judge := snap.Target, snap.Judge
	if snap.Mode != "replay" {
		live, err := r.repo.GetTarget(ctx, target.ID)
		if err != nil || domain.Fingerprint(live.EndpointURL) != snap.TargetEndpointHash {
			return target, judge, errors.New("实验目标地址已变更或删除，请新建实验")
		}
		target.EndpointURL = live.EndpointURL
		target.Config = map[string]any{"api_key": live.Config["api_key"]}
	}
	live, err := r.repo.GetJudgeSettings(ctx)
	if err != nil {
		return target, judge, err
	}
	if live != nil && domain.Fingerprint(live.BaseURL) == snap.JudgeEndpointHash {
		judge.BaseURL, judge.APIKey = live.BaseURL, live.APIKey
	}
	return target, judge, nil
}

func runVerdict(scores []domain.Score, policy domain.EvalPolicy, trace *domain.Trace) (string, bool) {
	if trace.Status != "OK" {
		return "EXEC_ERROR", false
	}
	if trace.HasLoop {
		return "OK", false
	}
	pass, total := 0.0, 0.0
	unknown, broken, mandatoryFail := false, false, false
	for _, sc := range scores {
		required := false
		for _, key := range policy.Required {
			if key == sc.Name {
				required = true
				break
			}
		}
		switch sc.EffectiveOutcome() {
		case "ERROR":
			broken = true
		case "UNKNOWN":
			unknown = true
		case "FAIL":
			if required {
				mandatoryFail = true
			}
		}
		w, ok := policy.Weights[sc.Name]
		if !ok {
			w = 1
		}
		total += w
		if sc.Valid() && sc.Passed {
			pass += w
		}
	}
	if mandatoryFail {
		return "OK", false
	}
	if broken {
		return "EVAL_ERROR", false
	}
	if unknown || total == 0 {
		return "UNKNOWN", false
	}
	threshold := 0.7
	if policy.Threshold != nil {
		threshold = *policy.Threshold
	}
	return "OK", pass/total >= threshold
}

func (r *ExperimentRunner) runTrial(ctx context.Context, exp *domain.Experiment, item domain.DatasetItem, trial int, arm string, target *domain.AgentTarget, judge *domain.JudgeSettings) (domain.ExperimentRun, error) {
	snap := exp.Snapshot
	run := domain.ExperimentRun{ID: "run_" + uuid.NewString()[:10], ExperimentID: exp.ID, DatasetItemID: item.ID, TrialIndex: trial, Arm: arm, Input: item.Input, ExpectedOutput: item.ExpectedOutput, CreatedAt: time.Now().UTC()}
	if item.Spec.Review == "pending" {
		run.Status = "UNKNOWN"
		return run, r.repo.SaveExperimentRun(ctx, &run)
	}
	var result AgentExecResult
	if snap.Mode == "replay" {
		t, ok := snap.Recordings[item.ID]
		if !ok {
			return run, errors.New("冻结快照缺少轨迹")
		}
		result = AgentExecResult{Trace: t, Observations: t.Observations}
	} else {
		result = ExecuteCase(ctx, exp.ProjectID, target, item, trial, arm, snap.Skill)
		if err := r.repo.SaveTrace(ctx, &result.Trace); err != nil {
			return run, err
		}
		if err := r.repo.SaveObservations(ctx, result.Observations); err != nil {
			return run, err
		}
	}
	run.TraceID, run.ActualOutput = result.Trace.ID, result.Trace.Output
	run.Evidence = result.Evidence
	if run.Evidence == nil {
		run.Evidence = MeasurementEvidence(result.Trace)
	}
	run.Tokens, run.CostUSD, run.LatencyMs = result.Trace.TotalTokens, result.Trace.TotalCostUSD, result.Trace.TotalLatencyMs
	if result.Trace.Status == "OK" {
		for _, ev := range snap.Evaluators {
			input := evaluator.EvalInput{ProjectID: exp.ProjectID, Trace: &result.Trace, Observations: result.Observations, Input: item.Input, ActualOutput: result.Trace.Output, ExpectedOutput: item.ExpectedOutput, ExpectedTrajectory: item.ExpectedTrajectory, Spec: item.Spec, ExperimentID: exp.ID, ExperimentRunID: run.ID}
			if len(item.Spec.Turns) > 0 {
				input.Input = strings.Join(append([]string{item.Input}, item.Spec.Turns...), "\n")
			}
			sc := r.engine.Evaluate(ctx, &ev, input, judge)
			if err := r.repo.SaveScore(ctx, &sc); err != nil {
				return run, err
			}
			run.Scores = append(run.Scores, sc)
		}
	}
	run.Status, run.Passed = runVerdict(run.Scores, snap.Policy, &result.Trace)
	return run, r.repo.SaveExperimentRun(ctx, &run)
}
