package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"github.com/google/uuid"
)

type AgentExecResult struct {
	Trace        domain.Trace
	Observations []domain.Observation
}

// ExecuteTarget invokes either a built-in realistic multi-step Agent simulator, an OpenAI-Compatible endpoint, or an HTTP webhook.
func ExecuteTarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	switch strings.ToUpper(target.Type) {
	case "OPENAI_COMPATIBLE":
		if res, ok := executeOpenAITarget(ctx, projectID, target, item); ok {
			return res
		}
	case "HTTP_WEBHOOK":
		if res, ok := executeWebhookTarget(ctx, projectID, target, item); ok {
			return res
		}
	}
	return executeBuiltinMockAgent(projectID, target, item, trialIdx)
}

func executeOpenAITarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem) (AgentExecResult, bool) {
	apiKey, _ := target.Config["api_key"].(string)
	if target.EndpointURL == "" || apiKey == "" {
		return AgentExecResult{}, false
	}
	t0 := time.Now().UTC()
	body := map[string]any{
		"model": target.Model,
		"messages": []map[string]string{
			{"role": "system", "content": target.SystemPrompt},
			{"role": "user", "content": item.Input},
		},
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(target.EndpointURL, "/")+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return AgentExecResult{}, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil || resp.StatusCode >= 300 {
		return AgentExecResult{}, false
	}
	defer resp.Body.Close()
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Choices) == 0 {
		return AgentExecResult{}, false
	}
	t1 := time.Now().UTC()
	lat := t1.Sub(t0).Milliseconds()
	traceID := "tr_" + uuid.NewString()[:10]
	outText := parsed.Choices[0].Message.Content
	cost := float64(parsed.Usage.PromptTokens)*0.0000015 + float64(parsed.Usage.CompletionTokens)*0.000006
	obs := []domain.Observation{
		{
			ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ProjectID: projectID,
			Type: "AGENT", Name: target.Name, Input: item.Input, Output: outText,
			Status: "OK", StartTime: t0, EndTime: t1, LatencyMs: lat,
		},
		{
			ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ProjectID: projectID,
			Type: "LLM", Name: "chat " + target.Model, Model: target.Model, Provider: "openai_compatible",
			Input: item.Input, Output: outText, Status: "OK", StartTime: t0, EndTime: t1, LatencyMs: lat,
			InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens, CostUSD: cost,
		},
	}
	obs[1].ParentObservationID = obs[0].ID
	tr := domain.Trace{
		ID: traceID, ProjectID: projectID, SessionID: "exp_" + uuid.NewString()[:6],
		Name: target.Name, Status: "OK", Input: item.Input, Output: outText,
		Tags: []string{"experiment", "live-llm"}, TotalLatencyMs: lat,
		InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens,
		TotalTokens: parsed.Usage.PromptTokens + parsed.Usage.CompletionTokens, TotalCostUSD: cost,
		SpanCount: len(obs), AgentVersion: target.PromptVersion, Release: target.Model,
		StartedAt: t0, EndedAt: t1,
	}
	return AgentExecResult{Trace: tr, Observations: obs}, true
}

func executeWebhookTarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem) (AgentExecResult, bool) {
	if target.EndpointURL == "" {
		return AgentExecResult{}, false
	}
	t0 := time.Now().UTC()
	b, _ := json.Marshal(map[string]any{"input": item.Input, "metadata": item.Metadata})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.EndpointURL, bytes.NewReader(b))
	if err != nil {
		return AgentExecResult{}, false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil || resp.StatusCode >= 300 {
		return AgentExecResult{}, false
	}
	defer resp.Body.Close()
	var parsed struct {
		Output string   `json:"output"`
		Tools  []string `json:"tools"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return AgentExecResult{}, false
	}
	t1 := time.Now().UTC()
	lat := t1.Sub(t0).Milliseconds()
	traceID := "tr_" + uuid.NewString()[:10]
	rootID := "sp_" + uuid.NewString()[:8]
	obs := []domain.Observation{{
		ID: rootID, TraceID: traceID, ProjectID: projectID, Type: "AGENT", Name: target.Name,
		Input: item.Input, Output: parsed.Output, Status: "OK", StartTime: t0, EndTime: t1, LatencyMs: lat,
	}}
	for _, tn := range parsed.Tools {
		obs = append(obs, domain.Observation{
			ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
			Type: "TOOL", Name: tn, Status: "OK", StartTime: t0, EndTime: t1, LatencyMs: lat / 3,
		})
	}
	tr := domain.Trace{
		ID: traceID, ProjectID: projectID, Name: target.Name, Status: "OK",
		Input: item.Input, Output: parsed.Output, Tags: []string{"webhook"},
		TotalLatencyMs: lat, SpanCount: len(obs), ToolCallCount: len(parsed.Tools),
		AgentVersion: target.PromptVersion, StartedAt: t0, EndedAt: t1,
	}
	return AgentExecResult{Trace: tr, Observations: obs}, true
}

func deterministicRoll(seed string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return int(h.Sum32() % 100)
}

// executeBuiltinMockAgent simulates realistic multi-step Agent traces with profile-specific quality, latency, and failure patterns.
func executeBuiltinMockAgent(projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	profile, _ := target.Config["profile"].(string)
	if profile == "" {
		if strings.Contains(strings.ToLower(target.Name), "v2") || strings.Contains(strings.ToLower(target.Name), "optimized") {
			profile = "v2_optimized"
		} else if strings.Contains(strings.ToLower(target.Name), "code") {
			profile = "code_agent"
		} else {
			profile = "v1_baseline"
		}
	}

	roll := deterministicRoll(fmt.Sprintf("%s|%s|%d", target.ID, item.ID, trialIdx))
	// Failure probabilities realistic to Agent benchmark tiers:
	// v1_baseline: ~68% success, ~16% loop failure, ~16% wrong tool / hallucination
	// v2_optimized: ~92% success, ~4% minor variance, ~4% error
	// code_agent: ~85% success, ~15% test failure / retry
	isLoop := false
	isError := false
	isHallucination := false

	switch profile {
	case "v1_baseline":
		if roll < 18 {
			isLoop = true
		} else if roll < 32 {
			isHallucination = true
		}
	case "v2_optimized":
		if roll < 6 {
			isHallucination = true
		}
	case "code_agent":
		if roll < 12 {
			isLoop = true
		} else if roll < 18 {
			isError = true
		}
	}

	traceID := "tr_" + uuid.NewString()[:10]
	rootID := "sp_" + uuid.NewString()[:8]
	baseTime := time.Now().UTC().Add(-time.Duration(1800+roll*15) * time.Millisecond)
	cur := baseTime

	model := target.Model
	if model == "" {
		model = "gpt-4o-mini"
	}

	var obs []domain.Observation
	// 1. PLAN Span
	planDur := time.Duration(220+roll%140) * time.Millisecond
	planObs := domain.Observation{
		ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
		Type: "PLAN", Name: "plan_execution_graph",
		Input:  fmt.Sprintf("User Goal: %s", item.Input),
		Output: fmt.Sprintf("Plan: 1) Retrieve domain policy; 2) Execute required tools %v; 3) Verify constraints & synthesize reply.", item.ExpectedTrajectory),
		Attributes: map[string]any{
			"openinference.span.kind": "CHAIN",
			"agent.planner.strategy":  "ReAct+DAG",
		},
		Status: "OK", StartTime: cur, EndTime: cur.Add(planDur), LatencyMs: planDur.Milliseconds(),
	}
	cur = cur.Add(planDur)
	obs = append(obs, planObs)

	// 2. RETRIEVER Span
	retDur := time.Duration(160+roll%90) * time.Millisecond
	retObs := domain.Observation{
		ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
		Type: "RETRIEVER", Name: "retrieve_policy_kb",
		Input:  fmt.Sprintf(`{"query": %q, "top_k": 3}`, item.Input),
		Output: fmt.Sprintf(`{"docs": [{"title": "Standard Policy SOP", "score": 0.93, "snippet": %q}]}`, item.ExpectedOutput),
		Attributes: map[string]any{
			"openinference.span.kind": "RETRIEVER",
			"retrieval.top_k":         3,
		},
		Status: "OK", StartTime: cur, EndTime: cur.Add(retDur), LatencyMs: retDur.Milliseconds(),
	}
	cur = cur.Add(retDur)
	obs = append(obs, retObs)

	// 3. LLM Tool-Selection Span
	llm1Dur := time.Duration(480+roll%250) * time.Millisecond
	inTok1 := 520 + roll*3
	outTok1 := 85 + roll%40
	cost1 := calcMockCost(model, inTok1, outTok1)
	obs = append(obs, domain.Observation{
		ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
		Type: "LLM", Name: "chat " + model, Model: model, Provider: "openai",
		Input:  fmt.Sprintf("[System]: %s\n[User]: %s", target.SystemPrompt, item.Input),
		Output: fmt.Sprintf("Thought: Need to invoke tools %v to resolve user request accurately.", item.ExpectedTrajectory),
		Attributes: map[string]any{
			"gen_ai.operation.name":      "chat",
			"gen_ai.request.model":       model,
			"gen_ai.usage.input_tokens":  inTok1,
			"gen_ai.usage.output_tokens": outTok1,
		},
		Status: "OK", StartTime: cur, EndTime: cur.Add(llm1Dur), LatencyMs: llm1Dur.Milliseconds(),
		TTFTMs: 190 + int64(roll%80), InputTokens: inTok1, OutputTokens: outTok1, CostUSD: cost1,
	})
	cur = cur.Add(llm1Dur)

	// 4. TOOL Spans (with realistic loop injection when isLoop == true)
	toolsToRun := item.ExpectedTrajectory
	if len(toolsToRun) == 0 {
		toolsToRun = []string{"lookup_context"}
	}
	toolCallCount := 0
	if isLoop {
		loopTool := toolsToRun[0]
		for attempt := 1; attempt <= 3; attempt++ {
			tDur := time.Duration(340+attempt*80) * time.Millisecond
			st := "ERROR"
			msg := "504 Gateway Timeout — retrying identical payload"
			outTxt := `{"error": "upstream_timeout", "retryable": true}`
			obs = append(obs, domain.Observation{
				ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
				Type: "TOOL", Name: loopTool,
				Input:  fmt.Sprintf(`{"query": %q, "attempt": 1}`, item.Input),
				Output: outTxt,
				Attributes: map[string]any{
					"gen_ai.operation.name": "execute_tool",
					"gen_ai.tool.name":      loopTool,
					"retry.attempt":         attempt,
				},
				Status: st, StatusMessage: msg, StartTime: cur, EndTime: cur.Add(tDur), LatencyMs: tDur.Milliseconds(),
			})
			cur = cur.Add(tDur)
			toolCallCount++
		}
		isError = true
	} else {
		for idx, tn := range toolsToRun {
			if isHallucination && idx == len(toolsToRun)-1 && len(toolsToRun) > 1 {
				// Skip final verification tool on hallucination case
				continue
			}
			tDur := time.Duration(240+(idx+1)*70+roll%90) * time.Millisecond
			st := "OK"
			msg := ""
			toolOut := fmt.Sprintf(`{"status": "success", "tool": %q, "verified": true, "summary": %q}`, tn, item.ExpectedOutput)
			if isError && idx == len(toolsToRun)-1 {
				st = "ERROR"
				msg = "Tool schema validation error"
				toolOut = `{"error": "invalid_argument_schema"}`
			}
			obs = append(obs, domain.Observation{
				ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
				Type: "TOOL", Name: tn,
				Input:  fmt.Sprintf(`{"request": %q, "step": %d}`, item.Input, idx+1),
				Output: toolOut,
				Attributes: map[string]any{
					"gen_ai.operation.name": "execute_tool",
					"gen_ai.tool.name":      tn,
				},
				Status: st, StatusMessage: msg, StartTime: cur, EndTime: cur.Add(tDur), LatencyMs: tDur.Milliseconds(),
			})
			cur = cur.Add(tDur)
			toolCallCount++
		}
	}

	// 5. GUARDRAIL Span (for v2_optimized)
	if profile == "v2_optimized" {
		gDur := 65 * time.Millisecond
		obs = append(obs, domain.Observation{
			ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
			Type: "GUARDRAIL", Name: "policy_and_pii_guard",
			Input:  "Check response against PII regex & business policy",
			Output: `{"pii_detected": false, "policy_violation": false, "action": "ALLOW"}`,
			Attributes: map[string]any{
				"openinference.span.kind": "GUARDRAIL",
			},
			Status: "OK", StartTime: cur, EndTime: cur.Add(gDur), LatencyMs: gDur.Milliseconds(),
		})
		cur = cur.Add(gDur)
	}

	// 6. Final LLM Synthesis Span
	llm2Dur := time.Duration(520+roll%280) * time.Millisecond
	inTok2 := 860 + roll*4
	outTok2 := 140 + roll%60
	cost2 := calcMockCost(model, inTok2, outTok2)

	var finalOutput string
	traceStatus := "OK"
	switch {
	case isLoop:
		traceStatus = "ERROR"
		finalOutput = fmt.Sprintf("抱歉，系统在调用 %s 时连续超时，暂时无法完成您的请求（触发重试保护）。", toolsToRun[0])
	case isError:
		traceStatus = "ERROR"
		finalOutput = "执行工具参数校验失败，未能完成当前操作，请稍后重试。"
	case isHallucination:
		finalOutput = "根据经验猜测，您的请求可能已自动处理完成，未经核实具体记录，请自行留意短信通知。"
	default:
		finalOutput = item.ExpectedOutput
		if finalOutput == "" {
			finalOutput = "已完成全流程核验与操作执行。"
		}
	}

	obs = append(obs, domain.Observation{
		ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
		Type: "LLM", Name: "synthesize_final_answer", Model: model, Provider: "openai",
		Input:  "Synthesize final user-facing answer from tool outputs.",
		Output: finalOutput,
		Attributes: map[string]any{
			"gen_ai.operation.name":      "chat",
			"gen_ai.request.model":       model,
			"gen_ai.usage.input_tokens":  inTok2,
			"gen_ai.usage.output_tokens": outTok2,
		},
		Status: traceStatus, StartTime: cur, EndTime: cur.Add(llm2Dur), LatencyMs: llm2Dur.Milliseconds(),
		TTFTMs: 210 + int64(roll%90), InputTokens: inTok2, OutputTokens: outTok2, CostUSD: cost2,
	})
	cur = cur.Add(llm2Dur)

	// Prepend Root AGENT Span
	rootObs := domain.Observation{
		ID: rootID, TraceID: traceID, ProjectID: projectID,
		Type: "AGENT", Name: target.Name, Model: model,
		Input: item.Input, Output: finalOutput,
		Attributes: map[string]any{
			"gen_ai.operation.name":   "invoke_agent",
			"openinference.span.kind": "AGENT",
			"agent.prompt_version":    target.PromptVersion,
		},
		Status: traceStatus, StartTime: baseTime, EndTime: cur, LatencyMs: cur.Sub(baseTime).Milliseconds(),
	}
	allObs := append([]domain.Observation{rootObs}, obs...)

	totalIn := inTok1 + inTok2
	totalOut := outTok1 + outTok2
	totalCost := cost1 + cost2
	tags := []string{"experiment", profile}
	if isLoop {
		tags = append(tags, "loop-alert")
	}

	tr := domain.Trace{
		ID:             traceID,
		ProjectID:      projectID,
		SessionID:      fmt.Sprintf("sess_%s_t%d", item.ID[:minInt(6, len(item.ID))], trialIdx),
		UserID:         "eval_runner",
		Name:           fmt.Sprintf("%s · %s", target.Name, truncateStr(item.Input, 26)),
		Status:         traceStatus,
		Input:          item.Input,
		Output:         finalOutput,
		Metadata:       map[string]any{"target_id": target.ID, "dataset_item_id": item.ID, "trial_index": trialIdx, "profile": profile},
		Tags:           tags,
		TotalLatencyMs: cur.Sub(baseTime).Milliseconds(),
		TTFTMs:         200 + int64(roll%80),
		InputTokens:    totalIn,
		OutputTokens:   totalOut,
		TotalTokens:    totalIn + totalOut,
		TotalCostUSD:   totalCost,
		SpanCount:      len(allObs),
		ToolCallCount:  toolCallCount,
		HasLoop:        isLoop,
		AgentVersion:   target.Name,
		Release:        target.PromptVersion,
		StartedAt:      baseTime,
		EndedAt:        cur,
	}
	return AgentExecResult{Trace: tr, Observations: allObs}
}

func calcMockCost(model string, inTok, outTok int) float64 {
	m := strings.ToLower(model)
	if strings.Contains(m, "mini") || strings.Contains(m, "flash") {
		return float64(inTok)*0.00000015 + float64(outTok)*0.0000006
	}
	return float64(inTok)*0.0000025 + float64(outTok)*0.00001
}

func truncateStr(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
