package diagnosis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/ingestion"
	"github.com/google/uuid"
)

type Options struct {
	Mode         string // "auto" (default) | "rule_only"
	ExtraContext string // Optional engineer-provided background hint
}

type Engine struct {
	httpClient *http.Client
}

func NewEngine() *Engine {
	return &Engine{
		httpClient: &http.Client{Timeout: 45 * time.Second},
	}
}

var categoryLabels = map[string]string{
	"NETWORK_GATEWAY":    "网关 / 上游服务不可用",
	"UPSTREAM_LLM_ERROR": "大模型上游调用异常",
	"RATE_LIMIT":         "接口限流 / 配额耗尽",
	"TIMEOUT":            "调用超时或请求取消",
	"TOOL_FAILURE":       "工具执行异常",
	"CONTEXT_OVERFLOW":   "上下文超限 / Token 计数异常",
	"LOOP_STUCK":         "工具调用死循环",
	"AUTH_CONFIG":        "鉴权 / 密钥或配置异常",
	"AGENT_LOGIC":        "Agent 编排或逻辑异常",
	"UNKNOWN":            "未知异常",
}

func CategoryLabel(cat string) string {
	if l, ok := categoryLabels[strings.ToUpper(cat)]; ok {
		return l
	}
	return categoryLabels["UNKNOWN"]
}

func normalizeSeverity(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "CRITICAL", "HIGH", "MEDIUM", "LOW":
		return strings.ToUpper(strings.TrimSpace(s))
	default:
		return "HIGH"
	}
}

func normalizeCategory(c string) string {
	key := strings.ToUpper(strings.TrimSpace(c))
	if _, ok := categoryLabels[key]; ok {
		return key
	}
	return "UNKNOWN"
}

var httpStatusRe = regexp.MustCompile(`(?i)(?:http[_\s-]?status["']?\s*[:=]\s*|status\s*code\s*[:=]?\s*|HTTP\s+)(4\d{2}|5\d{2})\b`)

// Diagnose analyzes an abnormal (or any inspected) trace together with its full call logs/observations.
// It always redacts secrets before building the log digest or calling an LLM.
func (e *Engine) Diagnose(
	ctx context.Context,
	trace *domain.Trace,
	obs []domain.Observation,
	judgeCfg *domain.JudgeSettings,
	opts Options,
) *domain.TraceDiagnosis {
	sorted := make([]domain.Observation, len(obs))
	copy(sorted, obs)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].StartTime.Before(sorted[j].StartTime)
	})

	redactedObs := redactObservations(sorted)
	digest, signals := buildLogDigestAndSignals(trace, redactedObs)
	diag := buildDeterministicDiagnosis(trace, redactedObs, digest, signals)

	useLLM := strings.ToLower(strings.TrimSpace(opts.Mode)) != "rule_only" &&
		judgeCfg != nil &&
		strings.TrimSpace(judgeCfg.BaseURL) != "" &&
		strings.TrimSpace(judgeCfg.APIKey) != ""

	if useLLM {
		allowLoopDiagnosis := signals.HasLoop || trace.Status != "OK" || len(signals.ErrorSpans) > 0
		if err := e.enrichWithLLM(ctx, diag, judgeCfg, strings.TrimSpace(opts.ExtraContext), allowLoopDiagnosis); err == nil {
			diag.AnalysisSource = "LLM_ASSISTED"
			diag.Model = judgeCfg.Model
		}
	}

	// Defense-in-depth redaction before saving
	diag.Summary = ingestion.RedactText(diag.Summary)
	diag.RootCause = ingestion.RedactText(diag.RootCause)
	diag.LogDigest = ingestion.RedactText(diag.LogDigest)
	for i := range diag.Evidence {
		diag.Evidence[i].Finding = ingestion.RedactText(diag.Evidence[i].Finding)
	}
	for i := range diag.Suggestions {
		diag.Suggestions[i].Action = ingestion.RedactText(diag.Suggestions[i].Action)
	}
	diag.Category = normalizeCategory(diag.Category)
	diag.CategoryLabel = CategoryLabel(diag.Category)
	diag.Severity = normalizeSeverity(diag.Severity)
	return diag
}

type diagnosticSignals struct {
	ErrorSpans       []domain.Observation
	LeafErrorSpans   []domain.Observation
	ErrorChain       []string
	HTTPStatuses     []string
	RequestIDs       []string
	HasLoop          bool
	LoopDetail       string
	CombinedErrText  string
	TotalLatencyMs   int64
	PrimaryErrorSpan *domain.Observation
}

func redactObservations(obs []domain.Observation) []domain.Observation {
	out := make([]domain.Observation, len(obs))
	for i, o := range obs {
		cp := o
		cp.Input = ingestion.RedactText(o.Input)
		cp.Output = ingestion.RedactText(o.Output)
		cp.StatusMessage = ingestion.RedactText(o.StatusMessage)
		if len(o.Attributes) > 0 {
			if red, ok := ingestion.Redact(o.Attributes).(map[string]any); ok {
				cp.Attributes = red
			}
		}
		out[i] = cp
	}
	return out
}

func parseAttrValue(attrs map[string]any, key string) any {
	if attrs == nil {
		return nil
	}
	v, ok := attrs[key]
	if !ok || v == nil {
		return nil
	}
	if s, ok := v.(string); ok {
		trimmed := strings.TrimSpace(s)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			var parsed any
			if json.Unmarshal([]byte(trimmed), &parsed) == nil {
				return parsed
			}
		}
		return trimmed
	}
	return v
}

func compactJSON(v any, maxRunes int) string {
	if v == nil {
		return ""
	}
	var s string
	if str, ok := v.(string); ok {
		s = strings.TrimSpace(str)
	} else {
		b, err := json.Marshal(v)
		if err != nil {
			s = fmt.Sprintf("%v", v)
		} else {
			s = string(b)
		}
	}
	return truncateRunes(ingestion.RedactText(s), maxRunes)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "...(truncated)"
}

func extractMapField(v any, keys ...string) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	for _, k := range keys {
		if val, exists := m[k]; exists && val != nil {
			switch t := val.(type) {
			case string:
				if strings.TrimSpace(t) != "" {
					return strings.TrimSpace(t)
				}
			case float64:
				if t != 0 {
					return fmt.Sprintf("%.0f", t)
				}
			case int:
				if t != 0 {
					return fmt.Sprintf("%d", t)
				}
			case map[string]any:
				if nested := extractMapField(t, keys...); nested != "" {
					return nested
				}
			}
		}
	}
	if details, ok := m["details"].(map[string]any); ok {
		return extractMapField(details, keys...)
	}
	return ""
}

func buildLogDigestAndSignals(trace *domain.Trace, obs []domain.Observation) (string, diagnosticSignals) {
	sig := diagnosticSignals{
		TotalLatencyMs: trace.TotalLatencyMs,
	}
	sig.HasLoop, sig.LoopDetail = ingestion.DetectLoop(obs)

	byID := map[string]domain.Observation{}
	hasErrorChild := map[string]bool{}
	for _, o := range obs {
		byID[o.ID] = o
		if o.Status == "ERROR" {
			sig.ErrorSpans = append(sig.ErrorSpans, o)
			if o.ParentObservationID != "" {
				hasErrorChild[o.ParentObservationID] = true
			}
		}
	}

	// Identify leaf error spans (deepest failure origins)
	for _, o := range sig.ErrorSpans {
		if !hasErrorChild[o.ID] {
			sig.LeafErrorSpans = append(sig.LeafErrorSpans, o)
		}
	}
	if len(sig.LeafErrorSpans) == 0 && len(sig.ErrorSpans) > 0 {
		sig.LeafErrorSpans = append(sig.LeafErrorSpans, sig.ErrorSpans[len(sig.ErrorSpans)-1])
	}

	// Pick the primary root failure span (prefer deepest/last leaf error with longest latency or HTTP/error details)
	if len(sig.LeafErrorSpans) > 0 {
		best := sig.LeafErrorSpans[len(sig.LeafErrorSpans)-1]
		for _, cand := range sig.LeafErrorSpans {
			if parseAttrValue(cand.Attributes, "doraeval.error") != nil && parseAttrValue(best.Attributes, "doraeval.error") == nil {
				best = cand
			} else if cand.LatencyMs > best.LatencyMs && (cand.Type == "LLM" || cand.Type == "TOOL") {
				best = cand
			}
		}
		cp := best
		sig.PrimaryErrorSpan = &cp

		// Walk up parent chain to show exact propagation path
		visited := map[string]bool{}
		cur := best
		for {
			label := fmt.Sprintf("[%s] %s (%dms)", cur.Type, cur.Name, cur.LatencyMs)
			if cur.StatusMessage != "" {
				label += " — " + truncateRunes(cur.StatusMessage, 80)
			}
			sig.ErrorChain = append(sig.ErrorChain, label)
			visited[cur.ID] = true
			if cur.ParentObservationID == "" || visited[cur.ParentObservationID] {
				break
			}
			parent, ok := byID[cur.ParentObservationID]
			if !ok {
				break
			}
			cur = parent
		}
	}

	httpSeen := map[string]bool{}
	reqIDSeen := map[string]bool{}
	var errTexts []string
	var sb strings.Builder

	fmt.Fprintf(&sb, "Trace: %s (id=%s, status=%s, agent=%s, total_latency=%dms, spans=%d, errors=%d, tokens=%d)\n",
		trace.Name, trace.ID, trace.Status, trace.AgentVersion, trace.TotalLatencyMs, len(obs), len(sig.ErrorSpans), trace.TotalTokens)
	if trace.Input != "" {
		fmt.Fprintf(&sb, "User Input: %s\n", truncateRunes(ingestion.RedactText(trace.Input), 500))
	}
	if trace.Output != "" {
		fmt.Fprintf(&sb, "Trace Output: %s\n", truncateRunes(ingestion.RedactText(trace.Output), 500))
	}
	if sig.HasLoop {
		fmt.Fprintf(&sb, "Loop Alert: %s\n", sig.LoopDetail)
	}
	if len(sig.ErrorChain) > 0 {
		fmt.Fprintf(&sb, "Error Propagation (root -> top): %s\n", strings.Join(sig.ErrorChain, " -> "))
	}

	sb.WriteString("\n--- Execution Timeline & Call Logs ---\n")
	for i, o := range obs {
		fmt.Fprintf(&sb, "%d. [%s] %s | id=%s | parent=%s | status=%s | latency=%dms",
			i+1, o.Type, o.Name, o.ID, o.ParentObservationID, o.Status, o.LatencyMs)
		if o.Model != "" {
			fmt.Fprintf(&sb, " | model=%s", o.Model)
		}
		if o.InputTokens > 0 || o.OutputTokens > 0 {
			fmt.Fprintf(&sb, " | tokens=%d/%d", o.InputTokens, o.OutputTokens)
		}
		sb.WriteString("\n")

		if o.StatusMessage != "" {
			fmt.Fprintf(&sb, "   status_message: %s\n", truncateRunes(o.StatusMessage, 400))
			if o.Status == "ERROR" {
				errTexts = append(errTexts, o.Name+": "+o.StatusMessage)
			}
		}

		doraErr := parseAttrValue(o.Attributes, "doraeval.error")
		if doraErr != nil {
			errJSON := compactJSON(doraErr, 1200)
			fmt.Fprintf(&sb, "   doraeval.error: %s\n", errJSON)
			errTexts = append(errTexts, errJSON)
			if hs := extractMapField(doraErr, "httpStatus", "http_status", "status_code", "statusCode"); hs != "" && !httpSeen[hs] {
				httpSeen[hs] = true
				sig.HTTPStatuses = append(sig.HTTPStatuses, hs)
			}
			if rid := extractMapField(doraErr, "requestId", "request_id", "trace_id"); rid != "" && !reqIDSeen[rid] {
				reqIDSeen[rid] = true
				sig.RequestIDs = append(sig.RequestIDs, rid)
			}
		}

		if o.Status == "ERROR" {
			if resp := parseAttrValue(o.Attributes, "doraeval.call.response"); resp != nil {
				respStr := compactJSON(resp, 900)
				fmt.Fprintf(&sb, "   doraeval.call.response: %s\n", respStr)
				errTexts = append(errTexts, respStr)
			}
			if req := parseAttrValue(o.Attributes, "doraeval.call.request"); req != nil {
				fmt.Fprintf(&sb, "   doraeval.call.request: %s\n", compactJSON(req, 700))
			}
			if evts := parseAttrValue(o.Attributes, "doraeval.events"); evts != nil {
				fmt.Fprintf(&sb, "   doraeval.events: %s\n", compactJSON(evts, 600))
			}
			if evts := parseAttrValue(o.Attributes, "otel.events"); evts != nil {
				fmt.Fprintf(&sb, "   otel.events: %s\n", compactJSON(evts, 600))
			}
			if o.Output != "" {
				fmt.Fprintf(&sb, "   output: %s\n", truncateRunes(o.Output, 400))
			}
		} else if o.Type == "TOOL" || o.Type == "LLM" {
			if o.Output != "" {
				fmt.Fprintf(&sb, "   output: %s\n", truncateRunes(o.Output, 240))
			}
		}

		// Regex scan for HTTP statuses in error strings
		if o.Status == "ERROR" {
			for _, m := range httpStatusRe.FindAllStringSubmatch(o.StatusMessage+" "+compactJSON(doraErr, 600), -1) {
				if len(m) > 1 && !httpSeen[m[1]] {
					httpSeen[m[1]] = true
					sig.HTTPStatuses = append(sig.HTTPStatuses, m[1])
				}
			}
		}
	}

	sig.CombinedErrText = strings.ToLower(strings.Join(errTexts, " | "))
	return truncateRunes(sb.String(), 11000), sig
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func buildDeterministicDiagnosis(
	trace *domain.Trace,
	obs []domain.Observation,
	digest string,
	sig diagnosticSignals,
) *domain.TraceDiagnosis {
	now := time.Now().UTC()
	category := "UNKNOWN"
	severity := "HIGH"
	summary := ""
	rootCause := ""
	var suggestions []domain.DiagnosisAction

	hasStatus := func(codes ...string) bool {
		for _, c := range codes {
			for _, s := range sig.HTTPStatuses {
				if s == c {
					return true
				}
			}
		}
		return false
	}

	switch {
	case sig.HasLoop:
		category = "LOOP_STUCK"
		severity = "CRITICAL"
		summary = "检测到 Agent 工具调用陷入死循环或无效重试：" + sig.LoopDetail
		rootCause = fmt.Sprintf("执行链路共包含 %d 个步骤（%d 个异常），循环检测发现重复调用相同工具与参数（%s），导致耗时飙升或任务终止。", len(obs), len(sig.ErrorSpans), sig.LoopDetail)
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "Agent编排", Action: "为相同工具+参数组合增加最大连续重试次数限制与退避熔断机制。"},
			{Priority: "P1", Owner: "提示词/工具定义", Action: "在工具失败返回中提供明确的纠错提示，引导模型切换策略而非重复调用。"},
		}
	case hasStatus("502", "503", "504") || containsAny(sig.CombinedErrText, "bad gateway", "ai gateway", "provider http failure", "service unavailable", "暂时无法响应"):
		category = "NETWORK_GATEWAY"
		severity = "CRITICAL"
		statusStr := strings.Join(sig.HTTPStatuses, "/")
		if statusStr == "" {
			statusStr = "5xx"
		}
		summary = fmt.Sprintf("上游大模型网关或模型提供方返回异常（HTTP %s），导致本次 Agent 对话中断（总耗时 %dms）。", statusStr, trace.TotalLatencyMs)
		rootCause = fmt.Sprintf("从调用链底部向上追踪，最深层异常发生在 %s，上游网关/模型通道返回 %s 错误并持续阻塞后向上冒泡至根 Agent，最终向用户返回兜底错误文案。",
			primarySpanLabel(sig.PrimaryErrorSpan), statusStr)
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "网关与上游模型", Action: fmt.Sprintf("排查 AI Gateway 与上游模型提供方在对应时间段的 %s 错误日志与健康状态，核查代理/出口链路稳定性。", statusStr)},
			{Priority: "P0", Owner: "Agent工程", Action: "为 LLM 网关调用配置合理的单次超时（如 30s~45s）与指数退避重试，并增加备用模型/通道自动降级（Fallback）。"},
			{Priority: "P1", Owner: "可观测性", Action: "确保上游网关透传并返回 requestId 以便与模型服务商快速联合定位。"},
		}
	case hasStatus("429") || containsAny(sig.CombinedErrText, "rate limit", "too many requests", "quota", "rpm", "tpm"):
		category = "RATE_LIMIT"
		severity = "HIGH"
		summary = "触发上游模型或网关限流 / 配额限制（HTTP 429），导致请求失败。"
		rootCause = fmt.Sprintf("异常起源于 %s，日志出现 429 / 限流特征，并发或 Token 消耗速率超过当前 API Key 额度上限。", primarySpanLabel(sig.PrimaryErrorSpan))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "运维配置", Action: "提升 API Key 配额或接入多 Key 轮询与备用通道。"},
			{Priority: "P1", Owner: "Agent工程", Action: "针对 429 响应增加带抖动（Jitter）的指数退避重试，并遵循 Retry-After 头。"},
		}
	case hasStatus("401", "403") || containsAny(sig.CombinedErrText, "unauthorized", "invalid api key", "forbidden", "authentication"):
		category = "AUTH_CONFIG"
		severity = "CRITICAL"
		summary = "鉴权或 API 密钥配置异常（HTTP 401/403），请求被上游拒绝。"
		rootCause = fmt.Sprintf("步骤 %s 出现鉴权失败信号，可能是密钥过期、权限不足、租户配置错误或环境变量未正确注入。", primarySpanLabel(sig.PrimaryErrorSpan))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "运维配置", Action: "核查环境变量/配置中心的 API Key、Base URL 与模型访问权限。"},
		}
	case containsAny(sig.CombinedErrText, "context length", "maximum context", "token", "too long") && containsAny(sig.CombinedErrText, "limit", "exceed", "count model input tokens", "overflow"):
		category = "CONTEXT_OVERFLOW"
		severity = "HIGH"
		summary = "输入上下文超限或 Token 计数环节异常，影响后续模型调用。"
		rootCause = fmt.Sprintf("链路中 %s 出现上下文/Token 相关异常（总 Token: %d），可能因对话历史或检索文档拼接过长触发窗口上限或计数接口失败。", primarySpanLabel(sig.PrimaryErrorSpan), trace.TotalTokens)
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "上下文管理", Action: "收紧历史消息与文档片段的窗口预算（window-budget），并在 Token 计数工具失败时降级为本地估算。"},
			{Priority: "P1", Owner: "检索优化", Action: "限制单次 RETRIEVER 召回片段数与单段最大字符数。"},
		}
	case containsAny(sig.CombinedErrText, "timeout", "deadline exceeded", "timed out", "context canceled") || trace.TotalLatencyMs >= 60000:
		category = "TIMEOUT"
		severity = "HIGH"
		summary = fmt.Sprintf("请求执行耗时过长（%dms）触发超时或被取消。", trace.TotalLatencyMs)
		rootCause = fmt.Sprintf("核心阻塞点位于 %s，长时间未收到上游完整响应，触发客户端/网关超时中断。", primarySpanLabel(sig.PrimaryErrorSpan))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "Agent工程", Action: "拆分超时阈值（连接超时、首字节 TTFT 超时、总超时），启用流式传输避免网关空闲断连。"},
			{Priority: "P1", Owner: "模型路由", Action: "对长耗时慢模型配置超时后自动切换低延迟备选模型。"},
		}
	case sig.PrimaryErrorSpan != nil && sig.PrimaryErrorSpan.Type == "TOOL":
		category = "TOOL_FAILURE"
		severity = "HIGH"
		summary = fmt.Sprintf("工具步骤「%s」执行失败，导致整体链路异常。", sig.PrimaryErrorSpan.Name)
		rootCause = fmt.Sprintf("最深层失败节点为工具 %s（耗时 %dms），返回错误：%s。", sig.PrimaryErrorSpan.Name, sig.PrimaryErrorSpan.LatencyMs, fallbackStr(sig.PrimaryErrorSpan.StatusMessage, "无显式 status_message，请核查结构化错误详情"))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "工具实现", Action: fmt.Sprintf("排查工具「%s」的入参校验、下游依赖可用性与异常兜底逻辑。", sig.PrimaryErrorSpan.Name)},
			{Priority: "P1", Owner: "Agent编排", Action: "对于非致命辅助工具（如 Token 统计）允许优雅降级，避免单点失败中断主流程。"},
		}
	case sig.PrimaryErrorSpan != nil && sig.PrimaryErrorSpan.Type == "LLM":
		category = "UPSTREAM_LLM_ERROR"
		severity = "HIGH"
		summary = fmt.Sprintf("模型调用「%s」执行异常，导致 Agent 未能完成回复。", sig.PrimaryErrorSpan.Name)
		rootCause = fmt.Sprintf("LLM Span %s（model=%s）返回错误：%s。", sig.PrimaryErrorSpan.Name, fallbackStr(sig.PrimaryErrorSpan.Model, "unknown"), fallbackStr(sig.PrimaryErrorSpan.StatusMessage, "请查看调用日志"))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P0", Owner: "模型与网关", Action: "核查对应模型可用性、请求参数合法性与上游错误响应体。"},
			{Priority: "P1", Owner: "Agent工程", Action: "为模型调用增加重试与备选模型降级策略。"},
		}
	case len(sig.ErrorSpans) == 0 && trace.Status == "OK":
		category = "AGENT_LOGIC"
		severity = "LOW"
		summary = "该 Trace 未检测到显式 Span 级 ERROR，执行状态为 OK。"
		rootCause = "当前链路所有 Span 均正常结束；如回复质量不符合预期，建议使用「立即运行自动评测」或检查检索/提示词日志。"
		suggestions = []domain.DiagnosisAction{
			{Priority: "P2", Owner: "质量评测", Action: "运行 LLM-as-a-Judge 评测核查任务完成度与上下文忠实度。"},
		}
	default:
		category = "AGENT_LOGIC"
		severity = "MEDIUM"
		summary = fmt.Sprintf("Trace 状态为 %s，共发现 %d 个异常步骤，需结合调用日志进一步定位。", trace.Status, len(sig.ErrorSpans))
		rootCause = fmt.Sprintf("异常主要集中在 %s 等步骤，但日志中未包含标准 HTTP 状态码或明确异常堆栈。", primarySpanLabel(sig.PrimaryErrorSpan))
		suggestions = []domain.DiagnosisAction{
			{Priority: "P1", Owner: "可观测性", Action: "通过 DoraEval SDK 上报完整的 doraeval.error（含 stacktrace / httpStatus / stage）以便精准归因。"},
		}
	}

	// Build concrete span evidence list from error spans (up to 6 most informative ones)
	evidence := make([]domain.DiagnosisEvidence, 0, len(sig.ErrorSpans))
	for _, o := range sig.ErrorSpans {
		findingParts := []string{}
		if o.StatusMessage != "" {
			findingParts = append(findingParts, truncateRunes(o.StatusMessage, 180))
		}
		if dErr := parseAttrValue(o.Attributes, "doraeval.error"); dErr != nil {
			findingParts = append(findingParts, "doraeval.error: "+compactJSON(dErr, 260))
		}
		if len(findingParts) == 0 {
			findingParts = append(findingParts, fmt.Sprintf("状态 ERROR，耗时 %dms", o.LatencyMs))
		}
		evidence = append(evidence, domain.DiagnosisEvidence{
			SpanID:   o.ID,
			SpanName: o.Name,
			SpanType: o.Type,
			Finding:  strings.Join(findingParts, " | "),
		})
		if len(evidence) >= 6 {
			break
		}
	}

	errorChain := sig.ErrorChain
	if errorChain == nil {
		errorChain = []string{}
	}

	return &domain.TraceDiagnosis{
		ID:             "diag_" + uuid.NewString()[:10],
		ProjectID:      trace.ProjectID,
		TraceID:        trace.ID,
		TraceName:      trace.Name,
		TraceStatus:    trace.Status,
		AgentVersion:   trace.AgentVersion,
		Severity:       severity,
		Category:       category,
		CategoryLabel:  CategoryLabel(category),
		Summary:        summary,
		RootCause:      rootCause,
		ErrorChain:     errorChain,
		Evidence:       evidence,
		Suggestions:    suggestions,
		LogDigest:      digest,
		AnalysisSource: "RULE_ENGINE",
		Status:         "OPEN",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

func primarySpanLabel(sp *domain.Observation) string {
	if sp == nil {
		return "未知步骤"
	}
	return fmt.Sprintf("[%s] %s (id=%s, %dms)", sp.Type, sp.Name, sp.ID, sp.LatencyMs)
}

func fallbackStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func (e *Engine) enrichWithLLM(
	ctx context.Context,
	base *domain.TraceDiagnosis,
	cfg *domain.JudgeSettings,
	extraContext string,
	allowLoopDiagnosis bool,
) error {
	extraBlock := ""
	if extraContext != "" {
		extraBlock = "\n[工程师补充背景]:\n" + truncateRunes(ingestion.RedactText(extraContext), 800) + "\n"
	}

	prompt := fmt.Sprintf(`你是一名资深的 AI Agent 分布式追踪与 SRE 故障诊断专家。请严格依据下方真实的脱敏调用日志，对该异常 Trace 进行深度根因诊断（Root Cause Analysis），并输出可落地的修复建议。

诊断要求：
1. 全部内容使用清晰、专业、简洁的**简体中文**。
2. 严禁编造日志中不存在的错误码、函数名或事实；严格引用日志中的真实 Span 名称、Span ID、HTTP 状态码、耗时、错误信息和传播顺序。
3. 区分「根因异常」与「次生/并发异常」（例如某些前置工具失败是否被兜底，真正导致对话失败的根因是哪一层）。
4. category 必须从以下枚举中精确选择其一：
   NETWORK_GATEWAY | UPSTREAM_LLM_ERROR | RATE_LIMIT | TIMEOUT | TOOL_FAILURE | CONTEXT_OVERFLOW | LOOP_STUCK | AUTH_CONFIG | AGENT_LOGIC | UNKNOWN
5. severity 必须从以下枚举中选择：CRITICAL | HIGH | MEDIUM | LOW
6. 严格仅输出合法 JSON 对象，结构如下：
{
  "severity": "CRITICAL",
  "category": "NETWORK_GATEWAY",
  "summary": "1~2 句话的高度凝练结论（说明核心故障点、关键状态码/耗时与业务影响）",
  "root_cause": "分点或分段详细分析故障发生的时间线、直接触发点、错误如何沿调用树向上冒泡，以及是否存在其他并发/次生异常",
  "error_chain": ["从最底层故障节点到顶层 Agent 的传播步骤描述"],
  "evidence": [{"span_id": "真实span id", "span_name": "真实span名", "span_type": "TOOL/LLM/AGENT等", "finding": "该步骤的关键日志证据"}],
  "suggestions": [{"priority": "P0|P1|P2", "owner": "网关与上游模型|Agent工程|工具实现|提示词与检索|运维配置", "action": "具体可执行的排查或修复措施"}]
}

[初步规则预判参考]:
- 分类: %s (%s)
- 摘要: %s
%s
[完整脱敏调用日志摘要]:
%s`,
		base.Category, base.CategoryLabel, base.Summary, extraBlock, base.LogDigest)

	reqBody := map[string]any{
		"model":       cfg.Model,
		"temperature": 0.1,
		"messages": []map[string]string{
			{"role": "system", "content": "你是一名严谨的 AI Agent SRE 故障诊断专家，必须仅返回合法 JSON 对象，所有分析均使用简体中文且严格忠实于给定日志。"},
			{"role": "user", "content": prompt},
		},
		"response_format": map[string]string{"type": "json_object"},
	}

	raw, statusCode, err := e.postCompletion(ctx, cfg, reqBody)
	if err != nil {
		return err
	}
	if statusCode == http.StatusBadRequest {
		delete(reqBody, "response_format")
		raw, statusCode, err = e.postCompletion(ctx, cfg, reqBody)
		if err != nil {
			return err
		}
	}
	if statusCode >= 300 {
		return fmt.Errorf("LLM diagnosis HTTP %d: %s", statusCode, truncateRunes(string(raw), 300))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return fmt.Errorf("invalid LLM diagnosis completion")
	}

	content := stripCodeFence(strings.TrimSpace(parsed.Choices[0].Message.Content))
	var out struct {
		Severity    string                     `json:"severity"`
		Category    string                     `json:"category"`
		Summary     string                     `json:"summary"`
		RootCause   string                     `json:"root_cause"`
		ErrorChain  []string                   `json:"error_chain"`
		Evidence    []domain.DiagnosisEvidence `json:"evidence"`
		Suggestions []domain.DiagnosisAction   `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return fmt.Errorf("invalid LLM diagnosis JSON: %w", err)
	}

	// A model can mistake repeated telemetry on a successful trace for a stuck
	// agent. Retain the entire rule-based report if that verdict lacks support.
	if !allowLoopDiagnosis && normalizeCategory(out.Category) == "LOOP_STUCK" {
		return fmt.Errorf("unsupported loop diagnosis on successful trace")
	}

	if out.Severity != "" {
		base.Severity = normalizeSeverity(out.Severity)
	}
	if out.Category != "" {
		base.Category = normalizeCategory(out.Category)
		base.CategoryLabel = CategoryLabel(base.Category)
	}
	if strings.TrimSpace(out.Summary) != "" {
		base.Summary = strings.TrimSpace(out.Summary)
	}
	if strings.TrimSpace(out.RootCause) != "" {
		base.RootCause = strings.TrimSpace(out.RootCause)
	}
	if len(out.ErrorChain) > 0 {
		base.ErrorChain = out.ErrorChain
	}
	if len(out.Evidence) > 0 {
		base.Evidence = out.Evidence
	}
	if len(out.Suggestions) > 0 {
		base.Suggestions = out.Suggestions
	}
	return nil
}

func (e *Engine) postCompletion(ctx context.Context, cfg *domain.JudgeSettings, reqBody map[string]any) ([]byte, int, error) {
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
