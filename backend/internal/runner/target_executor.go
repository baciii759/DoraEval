package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// ExecuteTarget invokes a real registered Agent Target (OPENAI_COMPATIBLE or HTTP_WEBHOOK).
// No mock/simulated fallback is used; misconfigurations or network failures return an ERROR trace.
func ExecuteTarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	switch strings.ToUpper(target.Type) {
	case "OPENAI_COMPATIBLE":
		return executeOpenAITarget(ctx, projectID, target, item, trialIdx)
	case "HTTP_WEBHOOK":
		return executeWebhookTarget(ctx, projectID, target, item, trialIdx)
	default:
		return errorTrace(projectID, target, item, trialIdx, fmt.Sprintf("unsupported target type: %s (expected OPENAI_COMPATIBLE or HTTP_WEBHOOK)", target.Type))
	}
}

func errorTrace(projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int, errMsg string) AgentExecResult {
	now := time.Now().UTC()
	traceID := "tr_" + uuid.NewString()[:10]
	obs := []domain.Observation{
		{
			ID:            "sp_" + uuid.NewString()[:8],
			TraceID:       traceID,
			ProjectID:     projectID,
			Type:          "AGENT",
			Name:          target.Name,
			Model:         target.Model,
			Input:         item.Input,
			Output:        "",
			Status:        "ERROR",
			StatusMessage: errMsg,
			StartTime:     now,
			EndTime:       now,
		},
	}
	tr := domain.Trace{
		ID:            traceID,
		ProjectID:     projectID,
		SessionID:     fmt.Sprintf("exp_%s_t%d", item.ID, trialIdx),
		UserID:        "eval_runner",
		Name:          target.Name,
		Status:        "ERROR",
		Input:         item.Input,
		Output:        "[EXECUTION ERROR] " + errMsg,
		Metadata:      map[string]any{"target_id": target.ID, "dataset_item_id": item.ID, "trial_index": trialIdx, "error": errMsg},
		Tags:          []string{"experiment", "error"},
		SpanCount:     1,
		AgentVersion:  target.Name,
		Release:       target.PromptVersion,
		StartedAt:     now,
		EndedAt:       now,
	}
	return AgentExecResult{Trace: tr, Observations: obs}
}

func executeOpenAITarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	if strings.TrimSpace(target.EndpointURL) == "" {
		return errorTrace(projectID, target, item, trialIdx, "OPENAI_COMPATIBLE target endpoint_url is empty")
	}
	apiKey, _ := target.Config["api_key"].(string)
	t0 := time.Now().UTC()
	msgs := []map[string]string{}
	if strings.TrimSpace(target.SystemPrompt) != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": target.SystemPrompt})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": item.Input})

	body := map[string]any{
		"model":    target.Model,
		"messages": msgs,
	}
	b, _ := json.Marshal(body)
	url := strings.TrimRight(target.EndpointURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return errorTrace(projectID, target, item, trialIdx, err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return errorTrace(projectID, target, item, trialIdx, "request failed: "+err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return errorTrace(projectID, target, item, trialIdx, fmt.Sprintf("upstream HTTP %d: %s", resp.StatusCode, string(raw)))
	}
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
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return errorTrace(projectID, target, item, trialIdx, "invalid chat/completions JSON response")
	}
	t1 := time.Now().UTC()
	lat := t1.Sub(t0).Milliseconds()
	traceID := "tr_" + uuid.NewString()[:10]
	outText := parsed.Choices[0].Message.Content
	cost := estimateModelCost(target.Model, parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens)
	rootID := "sp_" + uuid.NewString()[:8]
	obs := []domain.Observation{
		{
			ID: rootID, TraceID: traceID, ProjectID: projectID,
			Type: "AGENT", Name: target.Name, Model: target.Model,
			Input: item.Input, Output: outText, Status: "OK",
			StartTime: t0, EndTime: t1, LatencyMs: lat,
		},
		{
			ID: "sp_" + uuid.NewString()[:8], TraceID: traceID, ParentObservationID: rootID, ProjectID: projectID,
			Type: "LLM", Name: "chat " + target.Model, Model: target.Model, Provider: "openai_compatible",
			Input: item.Input, Output: outText, Status: "OK",
			StartTime: t0, EndTime: t1, LatencyMs: lat,
			InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens, CostUSD: cost,
		},
	}
	tr := domain.Trace{
		ID: traceID, ProjectID: projectID, SessionID: fmt.Sprintf("exp_%s_t%d", item.ID, trialIdx),
		UserID: "eval_runner", Name: target.Name, Status: "OK",
		Input: item.Input, Output: outText,
		Metadata:       map[string]any{"target_id": target.ID, "dataset_item_id": item.ID, "trial_index": trialIdx},
		Tags:           []string{"experiment", "openai-compatible"},
		TotalLatencyMs: lat,
		InputTokens:    parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens,
		TotalTokens:    parsed.Usage.PromptTokens + parsed.Usage.CompletionTokens,
		TotalCostUSD:   cost, SpanCount: len(obs),
		AgentVersion: target.Name, Release: target.PromptVersion,
		StartedAt: t0, EndedAt: t1,
	}
	return AgentExecResult{Trace: tr, Observations: obs}
}

func executeWebhookTarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	if strings.TrimSpace(target.EndpointURL) == "" {
		return errorTrace(projectID, target, item, trialIdx, "HTTP_WEBHOOK target endpoint_url is empty")
	}
	t0 := time.Now().UTC()
	b, _ := json.Marshal(map[string]any{"input": item.Input, "metadata": item.Metadata})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.EndpointURL, bytes.NewReader(b))
	if err != nil {
		return errorTrace(projectID, target, item, trialIdx, err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	if auth, _ := target.Config["api_key"].(string); auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return errorTrace(projectID, target, item, trialIdx, "webhook request failed: "+err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return errorTrace(projectID, target, item, trialIdx, fmt.Sprintf("webhook HTTP %d: %s", resp.StatusCode, string(raw)))
	}
	var parsed struct {
		Output       string   `json:"output"`
		Tools        []string `json:"tools"`
		InputTokens  int      `json:"input_tokens"`
		OutputTokens int      `json:"output_tokens"`
		CostUSD      float64  `json:"cost_usd"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return errorTrace(projectID, target, item, trialIdx, "invalid webhook JSON response: "+err.Error())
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
			Type: "TOOL", Name: tn, Status: "OK", StartTime: t0, EndTime: t1,
			LatencyMs: lat / int64(maxInt(1, len(parsed.Tools))),
		})
	}
	tr := domain.Trace{
		ID: traceID, ProjectID: projectID, SessionID: fmt.Sprintf("exp_%s_t%d", item.ID, trialIdx),
		UserID: "eval_runner", Name: target.Name, Status: "OK",
		Input: item.Input, Output: parsed.Output,
		Metadata:       map[string]any{"target_id": target.ID, "dataset_item_id": item.ID, "trial_index": trialIdx},
		Tags:           []string{"experiment", "webhook"},
		TotalLatencyMs: lat, InputTokens: parsed.InputTokens, OutputTokens: parsed.OutputTokens,
		TotalTokens: parsed.InputTokens + parsed.OutputTokens, TotalCostUSD: parsed.CostUSD,
		SpanCount: len(obs), ToolCallCount: len(parsed.Tools),
		AgentVersion: target.Name, Release: target.PromptVersion,
		StartedAt: t0, EndedAt: t1,
	}
	return AgentExecResult{Trace: tr, Observations: obs}
}

func estimateModelCost(model string, inTok, outTok int) float64 {
	m := strings.ToLower(model)
	if strings.Contains(m, "mini") || strings.Contains(m, "flash") || strings.Contains(m, "deepseek") {
		return float64(inTok)*0.00000015 + float64(outTok)*0.0000006
	}
	return float64(inTok)*0.0000025 + float64(outTok)*0.00001
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
