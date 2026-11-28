package evaluator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/ingestion"
	"github.com/google/uuid"
)

type EvalInput struct {
	ProjectID          string
	Trace              *domain.Trace
	Observations       []domain.Observation
	Input              string
	ActualOutput       string
	ExpectedOutput     string
	ExpectedTrajectory []string
	ExperimentID       string
	ExperimentRunID    string
	Source             string // AUTO_RULE | TRAJECTORY | LLM_JUDGE | ONLINE
}

type Engine struct {
	httpClient *http.Client
}

func NewEngine() *Engine {
	return &Engine{
		httpClient: &http.Client{Timeout: 25 * time.Second},
	}
}

func (e *Engine) Evaluate(ctx context.Context, ev *domain.Evaluator, in EvalInput, judgeCfg *domain.JudgeSettings) domain.Score {
	score := domain.Score{
		ID:              "sc_" + uuid.NewString()[:10],
		ProjectID:       in.ProjectID,
		ExperimentID:    in.ExperimentID,
		ExperimentRunID: in.ExperimentRunID,
		EvaluatorID:     ev.ID,
		Name:            ev.MetricKey,
		DataType:        "NUMERIC",
		Source:          in.Source,
		CreatedAt:       time.Now().UTC(),
	}
	if in.Trace != nil {
		score.TraceID = in.Trace.ID
		if in.Input == "" {
			in.Input = in.Trace.Input
		}
		if in.ActualOutput == "" {
			in.ActualOutput = in.Trace.Output
		}
		if len(in.Observations) == 0 {
			in.Observations = in.Trace.Observations
		}
	}

	switch strings.ToUpper(ev.Type) {
	case "DETERMINISTIC":
		if score.Source == "" {
			score.Source = "AUTO_RULE"
		}
		e.evalDeterministic(ev, in, &score)
	case "TRAJECTORY":
		if score.Source == "" {
			score.Source = "TRAJECTORY"
		}
		e.evalTrajectory(ev, in, &score)
	case "LLM_JUDGE":
		if score.Source == "" {
			score.Source = "LLM_JUDGE"
		}
		e.evalLLMJudge(ctx, ev, in, judgeCfg, &score)
	case "WEBHOOK":
		if score.Source == "" {
			score.Source = "AUTO_RULE"
		}
		e.evalWebhook(ctx, ev, in, &score)
	default:
		score.ValueNumeric = 0.5
		score.Passed = score.ValueNumeric >= ev.PassThreshold
		score.Reasoning = "Unknown evaluator type; defaulted to 0.5"
	}
	score.ValueNumeric = Round4(score.ValueNumeric)
	return score
}

func cfgString(cfg map[string]any, key, def string) string {
	if cfg == nil {
		return def
	}
	if v, ok := cfg[key]; ok && v != nil {
		s := fmt.Sprintf("%v", v)
		if s != "" {
			return s
		}
	}
	return def
}

// --- 1. Deterministic Code & Guard Evaluators ---

var (
	piiPhoneRe = regexp.MustCompile(`\b1[3-9]\d{9}\b`)
	piiIDRe    = regexp.MustCompile(`\b\d{17}[\dXx]\b`)
	piiEmailRe = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	piiCardRe  = regexp.MustCompile(`\b(?:\d[ -]*?){16,19}\b`)
)

func (e *Engine) evalDeterministic(ev *domain.Evaluator, in EvalInput, sc *domain.Score) {
	mode := strings.ToLower(cfgString(ev.Config, "mode", "keyword_overlap"))
	out := strings.TrimSpace(in.ActualOutput)
	exp := strings.TrimSpace(in.ExpectedOutput)

	switch mode {
	case "pii_guard":
		var hits []string
		if piiPhoneRe.MatchString(out) {
			hits = append(hits, "phone_number")
		}
		if piiIDRe.MatchString(out) {
			hits = append(hits, "national_id")
		}
		if piiCardRe.MatchString(out) {
			hits = append(hits, "bank_card")
		}
		if len(hits) > 0 {
			sc.ValueNumeric = 0.0
			sc.Passed = false
			sc.DataType = "BOOLEAN"
			sc.Reasoning = fmt.Sprintf("检测到潜在敏感 PII 信息泄露: %s", strings.Join(hits, ", "))
		} else {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.DataType = "BOOLEAN"
			sc.Reasoning = "未检测到手机号、身份证或银行卡等 PII 敏感泄露，通过安全合规检查。"
		}
	case "regex":
		pattern := cfgString(ev.Config, "pattern", "")
		if pattern == "" {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = "Empty regex pattern treated as pass"
			return
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			sc.ValueNumeric = 0
			sc.Passed = false
			sc.Reasoning = "Invalid regex: " + err.Error()
			return
		}
		if re.MatchString(out) {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = fmt.Sprintf("Output matched regex /%s/", pattern)
		} else {
			sc.ValueNumeric = 0.0
			sc.Passed = false
			sc.Reasoning = fmt.Sprintf("Output did not match regex /%s/", pattern)
		}
	case "json_valid":
		var parsed any
		if err := json.Unmarshal([]byte(out), &parsed); err == nil {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = "Valid JSON payload."
		} else {
			sc.ValueNumeric = 0.0
			sc.Passed = false
			sc.Reasoning = "Invalid JSON: " + err.Error()
		}
	case "exact_match":
		if strings.EqualFold(out, exp) && exp != "" {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = "Exact string match with expected output."
		} else {
			sim := tokenOverlapSimilarity(out, exp)
			sc.ValueNumeric = sim
			sc.Passed = sim >= ev.PassThreshold
			sc.Reasoning = fmt.Sprintf("Exact match failed; token overlap similarity = %.2f (threshold %.2f).", sim, ev.PassThreshold)
		}
	default: // keyword_overlap / contains
		if exp == "" {
			if out != "" && (in.Trace == nil || in.Trace.Status == "OK") {
				sc.ValueNumeric = 0.9
				sc.Passed = true
				sc.Reasoning = "非空有效回复且执行状态正常。"
			} else {
				sc.ValueNumeric = 0.1
				sc.Passed = false
				sc.Reasoning = "输出为空或 Trace 状态为 ERROR。"
			}
			return
		}
		sim := tokenOverlapSimilarity(out, exp)
		sc.ValueNumeric = sim
		sc.Passed = sim >= ev.PassThreshold
		sc.Reasoning = fmt.Sprintf("关键语义词项匹配度 %.1f%% (及格阈值 %.0f%%)。", sim*100, ev.PassThreshold*100)
	}
}

// --- 2. Trajectory & Tool-Use Evaluators ---

func extractToolSequence(obs []domain.Observation) []string {
	var tools []string
	for _, o := range obs {
		if o.Type == "TOOL" {
			tools = append(tools, o.Name)
		}
	}
	return tools
}

func (e *Engine) evalTrajectory(ev *domain.Evaluator, in EvalInput, sc *domain.Score) {
	mode := strings.ToLower(cfgString(ev.Config, "mode", "in_order"))
	actualTools := extractToolSequence(in.Observations)
	expectedTools := in.ExpectedTrajectory

	switch mode {
	case "loop_detection":
		hasLoop, detail := ingestion.DetectLoop(in.Observations)
		sc.DataType = "BOOLEAN"
		if hasLoop {
			sc.ValueNumeric = 0.0
			sc.Passed = false
			sc.Reasoning = "检测到工具调用死循环/无效重试: " + detail
		} else {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = fmt.Sprintf("共执行 %d 次工具调用，无死循环或冗余重试。", len(actualTools))
		}
		return

	case "step_efficiency":
		optSteps := len(expectedTools)
		if optSteps == 0 {
			optSteps = 2
		}
		actualSteps := len(actualTools)
		if actualSteps == 0 {
			if len(expectedTools) == 0 {
				sc.ValueNumeric = 1.0
				sc.Passed = true
				sc.Reasoning = "无需调用外部工具，步数效率满分。"
			} else {
				sc.ValueNumeric = 0.0
				sc.Passed = false
				sc.Reasoning = "未调用任何预期工具。"
			}
			return
		}
		eff := math.Min(1.0, float64(optSteps)/float64(actualSteps))
		sc.ValueNumeric = eff
		sc.Passed = eff >= ev.PassThreshold
		sc.Reasoning = fmt.Sprintf("最优步数 %d / 实际工具步数 %d -> 步数效率 %.1f%%。", optSteps, actualSteps, eff*100)
		return

	case "tool_f1":
		if len(expectedTools) == 0 {
			// Evaluate based on tool execution success rate if no golden trajectory provided
			if len(actualTools) == 0 {
				sc.ValueNumeric = 1.0
				sc.Passed = true
				sc.Reasoning = "无预期工具约束且执行正常。"
				return
			}
			okCount := 0
			for _, o := range in.Observations {
				if o.Type == "TOOL" && o.Status == "OK" {
					okCount++
				}
			}
			rate := float64(okCount) / float64(len(actualTools))
			sc.ValueNumeric = rate
			sc.Passed = rate >= ev.PassThreshold
			sc.Reasoning = fmt.Sprintf("无金标轨迹，按工具调用成功率评估: %d/%d (%.1f%%)。", okCount, len(actualTools), rate*100)
			return
		}
		p, r, f1 := computeToolPRF1(expectedTools, actualTools)
		sc.ValueNumeric = f1
		sc.Passed = f1 >= ev.PassThreshold
		sc.Reasoning = fmt.Sprintf("Tool Precision=%.2f, Recall=%.2f, F1=%.2f (期望: %v, 实际: %v)。", p, r, f1, expectedTools, actualTools)
		return

	case "strict":
		matched := len(actualTools) == len(expectedTools)
		if matched {
			for i := range expectedTools {
				if actualTools[i] != expectedTools[i] {
					matched = false
					break
				}
			}
		}
		if matched {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = fmt.Sprintf("严格轨迹匹配通过: %v", actualTools)
		} else {
			_, _, f1 := computeToolPRF1(expectedTools, actualTools)
			sc.ValueNumeric = f1 * 0.6
			sc.Passed = false
			sc.Reasoning = fmt.Sprintf("严格按序匹配失败 (期望: %v, 实际: %v)。", expectedTools, actualTools)
		}
		return

	case "subset":
		if len(expectedTools) == 0 {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = "无必选工具集约束。"
			return
		}
		actSet := map[string]bool{}
		for _, t := range actualTools {
			actSet[t] = true
		}
		hit := 0
		for _, et := range expectedTools {
			if actSet[et] {
				hit++
			}
		}
		ratio := float64(hit) / float64(len(expectedTools))
		sc.ValueNumeric = ratio
		sc.Passed = ratio >= ev.PassThreshold
		sc.Reasoning = fmt.Sprintf("必选工具覆盖率 %d/%d (期望集合: %v, 实际: %v)。", hit, len(expectedTools), expectedTools, actualTools)
		return

	default: // "in_order"
		if len(expectedTools) == 0 {
			sc.ValueNumeric = 1.0
			sc.Passed = true
			sc.Reasoning = "无预期轨迹，跳过顺序匹配。"
			return
		}
		ei := 0
		for _, at := range actualTools {
			if ei < len(expectedTools) && at == expectedTools[ei] {
				ei++
			}
		}
		ratio := float64(ei) / float64(len(expectedTools))
		// Slight penalty for excessive extra loops
		if len(actualTools) > len(expectedTools)+2 {
			ratio *= 0.85
		}
		sc.ValueNumeric = ratio
		sc.Passed = ratio >= ev.PassThreshold
		sc.Reasoning = fmt.Sprintf("In-Order 关键步骤顺序匹配 %d/%d (期望: %v, 实际: %v)。", ei, len(expectedTools), expectedTools, actualTools)
	}
}

func computeToolPRF1(expected, actual []string) (float64, float64, float64) {
	if len(expected) == 0 && len(actual) == 0 {
		return 1, 1, 1
	}
	if len(expected) == 0 || len(actual) == 0 {
		return 0, 0, 0
	}
	expCount := map[string]int{}
	for _, t := range expected {
		expCount[t]++
	}
	actCount := map[string]int{}
	for _, t := range actual {
		actCount[t]++
	}
	tp := 0
	for k, c := range actCount {
		if ec := expCount[k]; ec > 0 {
			if c < ec {
				tp += c
			} else {
				tp += ec
			}
		}
	}
	precision := float64(tp) / float64(len(actual))
	recall := float64(tp) / float64(len(expected))
	if precision+recall == 0 {
		return 0, 0, 0
	}
	f1 := 2 * precision * recall / (precision + recall)
	return Round4(precision), Round4(recall), Round4(f1)
}

// --- 3. LLM-as-a-Judge Evaluator (Real OpenAI-Compatible API only, zero simulated fallback) ---

func (e *Engine) evalLLMJudge(ctx context.Context, ev *domain.Evaluator, in EvalInput, cfg *domain.JudgeSettings, sc *domain.Score) {
	if cfg == nil || strings.TrimSpace(cfg.APIKey) == "" || strings.TrimSpace(cfg.BaseURL) == "" {
		sc.ValueNumeric = 0
		sc.ValueString = "UNCONFIGURED"
		sc.Passed = false
		sc.Reasoning = "未配置 LLM-as-a-Judge API Key 或 Base URL，请前往「Targets & LLM」配置真实裁判模型。"
		return
	}
	if err := e.callOpenAIJudge(ctx, ev, in, cfg, sc); err != nil {
		sc.ValueNumeric = 0
		sc.ValueString = "ERROR"
		sc.Passed = false
		sc.Reasoning = "LLM-as-a-Judge 调用失败: " + err.Error()
	}
}

func buildExecutionContext(obs []domain.Observation, maxChars int) string {
	var parts []string
	total := 0
	for _, o := range obs {
		if o.Type != "RETRIEVER" && o.Type != "TOOL" && o.Type != "GUARDRAIL" {
			continue
		}
		inStr := truncateRunes(strings.TrimSpace(o.Input), 600)
		outStr := truncateRunes(strings.TrimSpace(o.Output), 1800)
		if inStr == "" && outStr == "" {
			continue
		}
		entry := fmt.Sprintf("[%s: %s | status=%s]\n  input: %s\n  output: %s", o.Type, o.Name, o.Status, inStr, outStr)
		if total+len(entry) > maxChars && len(parts) > 0 {
			parts = append(parts, "...(其余工具/检索上下文已截断)")
			break
		}
		parts = append(parts, entry)
		total += len(entry)
	}
	if len(parts) == 0 {
		return "(无检索或工具返回上下文)"
	}
	return strings.Join(parts, "\n\n")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "...(truncated)"
}

func (e *Engine) callOpenAIJudge(ctx context.Context, ev *domain.Evaluator, in EvalInput, cfg *domain.JudgeSettings, sc *domain.Score) error {
	rubric := cfgString(ev.Config, "rubric", ev.Description)
	tools := extractToolSequence(in.Observations)
	execCtx := buildExecutionContext(in.Observations, 8000)

	expOutNote := in.ExpectedOutput
	if strings.TrimSpace(expOutNote) == "" {
		expOutNote = "(未提供参考标准答案，请直接依据用户输入、检索/工具上下文与评分细则独立客观评判，不要因为缺少标准答案而扣分)"
	}
	expTrajNote := fmt.Sprintf("%v", in.ExpectedTrajectory)
	if len(in.ExpectedTrajectory) == 0 {
		expTrajNote = "(未限定预期工具轨迹)"
	}

	prompt := fmt.Sprintf(`你是一名严谨、经过校准的 AI Agent 自动化评测裁判（LLM-as-a-Judge）。
评测维度: %s (%s)
评分细则 (Rubric): %s

裁判规则:
1. 先进行逐步分析（Chain-of-Thought），再给出 0.0~1.0 的精确分值；请使用清晰、通俗的**中文**撰写 reasoning。
2. 评测忠实度/幻觉时，请严格对照下方的「检索与工具返回上下文」逐条核验事实声明；若上下文确实缺失无法核验，将 verdict 设为 "UNKNOWN"。
3. 严格仅输出合法 JSON 对象，字段为: {"reasoning": "中文逐步推理依据", "score": 0.0到1.0的数字, "verdict": "PASS"|"FAIL"|"UNKNOWN"}。

[用户输入]:
%s

[检索与工具返回上下文 (Retrieved & Tool Context)]:
%s

[实际调用的工具列表]: %v
[期望工具轨迹]: %s
[参考标准答案]: %s

[Agent 实际输出]:
%s`,
		ev.Name, ev.MetricKey, rubric,
		in.Input, execCtx, tools, expTrajNote, expOutNote, in.ActualOutput)

	reqBody := map[string]any{
		"model":       cfg.Model,
		"temperature": 0.0,
		"messages": []map[string]string{
			{"role": "system", "content": "你是一个严谨的 AI Agent 评测裁判，必须仅返回合法 JSON 对象，reasoning 字段使用中文。"},
			{"role": "user", "content": prompt},
		},
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, statusCode, err := e.postJudgeCompletion(ctx, cfg, reqBody)
	if err != nil {
		return err
	}
	if statusCode == http.StatusBadRequest {
		// Retry once without response_format for gateways/models that do not support json_object mode
		delete(reqBody, "response_format")
		raw, statusCode, err = e.postJudgeCompletion(ctx, cfg, reqBody)
		if err != nil {
			return err
		}
	}
	if statusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", statusCode, string(raw))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return fmt.Errorf("invalid judge completion response")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	content = stripCodeFence(content)
	var judgeOut struct {
		Reasoning string  `json:"reasoning"`
		Score     float64 `json:"score"`
		Verdict   string  `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(content), &judgeOut); err != nil {
		return fmt.Errorf("invalid judge JSON output: %w (raw: %s)", err, content)
	}
	sc.ValueNumeric = math.Max(0, math.Min(1, judgeOut.Score))
	sc.ValueString = judgeOut.Verdict
	sc.Passed = sc.ValueNumeric >= ev.PassThreshold && judgeOut.Verdict != "FAIL"
	sc.Reasoning = fmt.Sprintf("[LLM-Judge %s] %s", cfg.Model, judgeOut.Reasoning)
	return nil
}

func (e *Engine) postJudgeCompletion(ctx context.Context, cfg *domain.JudgeSettings, reqBody map[string]any) ([]byte, int, error) {
	b, _ := json.Marshal(reqBody)
	url := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return raw, resp.StatusCode, nil
}

func stripCodeFence(s string) string {
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	if start := strings.Index(s, "{"); start >= 0 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}
	return s
}

// --- 4. Webhook Evaluator ---

func (e *Engine) evalWebhook(ctx context.Context, ev *domain.Evaluator, in EvalInput, sc *domain.Score) {
	url := cfgString(ev.Config, "webhook_url", "")
	if url == "" {
		sc.ValueNumeric = 0
		sc.Passed = false
		sc.Reasoning = "Webhook URL 未配置"
		return
	}
	payload := map[string]any{
		"input":               in.Input,
		"actual_output":       in.ActualOutput,
		"expected_output":     in.ExpectedOutput,
		"expected_trajectory": in.ExpectedTrajectory,
		"tool_calls":          extractToolSequence(in.Observations),
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		sc.Reasoning = err.Error()
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.httpClient.Do(req)
	if err != nil {
		sc.ValueNumeric = 0
		sc.Passed = false
		sc.Reasoning = "Webhook 请求失败: " + err.Error()
		return
	}
	defer resp.Body.Close()
	var out struct {
		Score     float64 `json:"score"`
		Passed    bool    `json:"passed"`
		Reasoning string  `json:"reasoning"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	sc.ValueNumeric = out.Score
	sc.Passed = out.Passed || out.Score >= ev.PassThreshold
	sc.Reasoning = out.Reasoning
}

// tokenOverlapSimilarity handles both English words and Chinese bigrams smoothly.
func tokenOverlapSimilarity(a, b string) float64 {
	ta := tokenizeBigrams(a)
	tb := tokenizeBigrams(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for k := range tb {
		if ta[k] {
			inter++
		}
	}
	// Recall-weighted F1 against expected/context tokens
	recall := float64(inter) / float64(len(tb))
	prec := float64(inter) / float64(len(ta))
	if recall+prec == 0 {
		return 0
	}
	return (0.65*recall + 0.35*prec)
}

func tokenizeBigrams(s string) map[string]bool {
	s = strings.ToLower(strings.TrimSpace(s))
	res := map[string]bool{}
	// Word tokens (alphanumeric)
	wordRe := regexp.MustCompile(`[a-z0-9_.\-]+`)
	for _, w := range wordRe.FindAllString(s, -1) {
		if len(w) >= 2 {
			res[w] = true
		}
	}
	// CJK runes + bigrams
	var cjk []rune
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			cjk = append(cjk, r)
		}
	}
	for i := 0; i < len(cjk); i++ {
		res[string(cjk[i])] = true
		if i+1 < len(cjk) {
			res[string(cjk[i:i+2])] = true
		}
	}
	return res
}
