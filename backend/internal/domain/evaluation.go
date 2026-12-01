package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// CaseSpec contains only evaluation-side data. It is never sent to the target.
type CaseSpec struct {
	Turns           []string            `json:"turns,omitempty"`
	Calls           []CallExpectation   `json:"calls,omitempty"`
	Ordered         bool                `json:"ordered,omitempty"`
	Budget          ExecutionBudget     `json:"budget,omitempty"`
	ShouldTrigger   *bool               `json:"should_trigger,omitempty"`
	ExpectedChanges []ChangeExpectation `json:"expected_changes,omitempty"`
	Review          string              `json:"review,omitempty"`
}
type ChangeExpectation struct {
	Action string `json:"action"`
	Target string `json:"target_id"`
	Topic  string `json:"topic"`
}
type CallExpectation struct {
	Name      string         `json:"name"`
	Turn      int            `json:"turn,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
	Result    map[string]any `json:"result,omitempty"`
	Status    string         `json:"status,omitempty"`
}
type ExecutionBudget struct {
	Tokens     *int   `json:"tokens,omitempty"`
	DurationMS *int64 `json:"duration_ms,omitempty"`
}
type EvalPolicy struct {
	Required    []string           `json:"required,omitempty"`
	Weights     map[string]float64 `json:"weights,omitempty"`
	Threshold   *float64           `json:"threshold,omitempty"`
	MinCoverage *float64           `json:"min_coverage,omitempty"`
}
type ExperimentSnapshot struct {
	EngineVersion      string           `json:"engine_version"`
	TargetEndpointHash string           `json:"target_endpoint_hash"`
	JudgeEndpointHash  string           `json:"judge_endpoint_hash"`
	DatasetVersion     string           `json:"dataset_version"`
	Items              []DatasetItem    `json:"items"`
	Target             AgentTarget      `json:"target"`
	Evaluators         []Evaluator      `json:"evaluators"`
	Judge              JudgeSettings    `json:"judge"`
	Policy             EvalPolicy       `json:"policy"`
	Mode               string           `json:"mode"`
	Recordings         map[string]Trace `json:"recordings,omitempty"`
	Skill              *SkillAsset      `json:"skill,omitempty"`
}

func Fingerprint(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func EvalVersion(e *Evaluator, judge *JudgeSettings) string {
	var model, endpoint string
	if e.Type == "LLM_JUDGE" && judge != nil {
		model, endpoint = judge.Model, judge.BaseURL
	}
	return Fingerprint([]any{e.ID, e.Type, e.MetricKey, e.Description, e.Config, e.PassThreshold, model, endpoint})
}
func (s Score) EffectiveOutcome() string {
	if s.Outcome != "" {
		return s.Outcome
	}
	switch s.ValueString {
	case "UNKNOWN":
		return "UNKNOWN"
	case "ERROR", "UNCONFIGURED":
		return "ERROR"
	}
	if s.Passed {
		return "PASS"
	}
	return "FAIL"
}
func (s Score) Valid() bool { o := s.EffectiveOutcome(); return o == "PASS" || o == "FAIL" }
func (s CaseSpec) Check() error {
	if s.Review != "" && s.Review != "approved" && s.Review != "pending" {
		return fmt.Errorf("未知的复核状态")
	}
	if len(s.Turns) > 100 || len(s.Calls) > 100 {
		return fmt.Errorf("每个样本最多 100 轮或 100 条工具断言")
	}
	for _, q := range s.Turns {
		if strings.TrimSpace(q) == "" {
			return fmt.Errorf("对话轮次不能为空")
		}
	}
	for _, c := range s.Calls {
		if c.Name == "" || c.Turn < 0 {
			return fmt.Errorf("工具断言需要名称和有效轮次")
		}
	}
	if s.Budget.Tokens != nil && *s.Budget.Tokens < 0 || s.Budget.DurationMS != nil && *s.Budget.DurationMS < 0 {
		return fmt.Errorf("预算不能为负")
	}
	for _, c := range s.ExpectedChanges {
		if c.Action != "existing" && c.Action != "new" || c.Target == "" || strings.TrimSpace(c.Topic) == "" {
			return fmt.Errorf("主题断言需要 new/existing、目标 ID 和主题")
		}
	}
	return nil
}
