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
	Evidence     *domain.SkillEvidence
}

type turnMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type observedTool struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Result    json.RawMessage `json:"result"`
	Status    string          `json:"status"`
}

type turnResult struct {
	output              string
	tokensIn, tokensOut *int
	cost                *float64
	costEstimated       bool
	tools               []observedTool
	selectedSkills      *[]string
	previewUnchanged    *bool
}

func ExecuteTarget(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int) AgentExecResult {
	return ExecuteCase(ctx, projectID, target, item, trialIdx, "", nil)
}

// Each execution has a new session, even for the same item and trial. Only the
// observed assistant reply is fed into the following turn.
func ExecuteCase(ctx context.Context, projectID string, target *domain.AgentTarget, item domain.DatasetItem, trialIdx int, arm string, skill *domain.SkillAsset) AgentExecResult {
	start := time.Now().UTC()
	traceID := "tr_" + uuid.NewString()
	root := domain.Observation{
		ID: "sp_" + uuid.NewString(), TraceID: traceID, ProjectID: projectID, Type: "AGENT", Name: target.Name,
		Input: item.Input, Status: "OK", StartTime: start, Model: target.Model,
	}
	tr := domain.Trace{ID: traceID, SessionID: "eval_" + uuid.NewString(), ProjectID: projectID, UserID: "eval_runner", Name: target.Name, Input: item.Input,
		StartedAt: start, Status: "OK", AgentVersion: target.Name, Release: target.PromptVersion,
		Metadata: map[string]any{"target_id": target.ID, "dataset_item_id": item.ID, "trial_index": trialIdx}, Tags: []string{"experiment", strings.ToLower(target.Type)}}
	result := AgentExecResult{Observations: []domain.Observation{root}, Evidence: &domain.SkillEvidence{}}
	if skill != nil {
		result.Evidence = &domain.SkillEvidence{SkillID: skill.ID, ShouldTrigger: item.Spec.ShouldTrigger}
		tr.Metadata["skill_arm"] = arm
	}
	messages := []turnMessage{}
	if strings.ToUpper(target.Type) == "OPENAI_COMPATIBLE" && target.SystemPrompt != "" {
		messages = append(messages, turnMessage{"system", target.SystemPrompt})
	}
	inputs := append([]string{item.Input}, item.Spec.Turns...)
	allSelectionsKnown, triggered, allTokensKnown, allCostsKnown := true, false, true, true
	var previewUnchanged *bool
	for index, input := range inputs {
		messages = append(messages, turnMessage{"user", input})
		began := time.Now().UTC()
		response, err := invokeTurn(ctx, target, item, arm, skill, tr.SessionID, index+1, messages)
		ended := time.Now().UTC()
		tr.TotalLatencyMs += ended.Sub(began).Milliseconds()
		kind := "AGENT"
		if strings.EqualFold(target.Type, "OPENAI_COMPATIBLE") {
			kind = "LLM"
		}
		turn := domain.Observation{ID: "sp_" + uuid.NewString(), ParentObservationID: root.ID, TraceID: traceID, ProjectID: projectID,
			Type: kind, Name: fmt.Sprintf("turn %d", index+1), Input: input, StartTime: began, EndTime: ended, LatencyMs: ended.Sub(began).Milliseconds(),
			Status: "OK", Model: target.Model, Attributes: map[string]any{"turn": index + 1}}
		if err != nil {
			turn.Status = "ERROR"
			turn.StatusMessage = err.Error()
			result.Observations = append(result.Observations, turn)
			tr.Status = "ERROR"
			tr.Metadata["error"] = err.Error()
			tr.Output = "[EXECUTION ERROR] " + err.Error()
			allTokensKnown, allSelectionsKnown, allCostsKnown = false, false, false
			break
		}
		turn.Output = response.output
		if response.tokensIn != nil {
			turn.InputTokens = *response.tokensIn
			tr.InputTokens += *response.tokensIn
		}
		if response.tokensOut != nil {
			turn.OutputTokens = *response.tokensOut
			tr.OutputTokens += *response.tokensOut
		}
		if response.tokensIn == nil || response.tokensOut == nil {
			allTokensKnown = false
		}
		if response.cost != nil {
			tr.TotalCostUSD += *response.cost
			turn.CostUSD = *response.cost
			if response.costEstimated {
				allCostsKnown = false
				tr.Metadata["cost_estimated"] = true
			}
		} else {
			allCostsKnown = false
		}
		if response.selectedSkills == nil {
			allSelectionsKnown = false
		} else {
			turn.Attributes["selected_skills"] = *response.selectedSkills
			if skill != nil {
				for _, used := range *response.selectedSkills {
					if used != "" && (used == skill.Slug || used == skill.ID) {
						triggered = true
					}
				}
			}
		}
		if response.previewUnchanged != nil {
			turn.Attributes["preview_unchanged"] = *response.previewUnchanged
		}
		if previewUnchanged == nil || *previewUnchanged {
			previewUnchanged = response.previewUnchanged
		}
		result.Observations = append(result.Observations, turn)
		for i, t := range response.tools {
			result.Observations = append(result.Observations, domain.Observation{
				ID: "sp_" + uuid.NewString(), ParentObservationID: turn.ID, TraceID: traceID, ProjectID: projectID,
				Type: "TOOL", Name: t.Name, Input: string(t.Arguments), Output: string(t.Result), Status: t.Status,
				StartTime: began, EndTime: began, Attributes: map[string]any{"turn": index + 1, "call_index": i + 1, "timing_measured": false},
			})
		}
		tr.ToolCallCount += len(response.tools)
		tr.Output = response.output
		messages = append(messages, turnMessage{"assistant", response.output})
	}
	tr.EndedAt = time.Now().UTC()
	tr.SpanCount = len(result.Observations)
	tr.TotalTokens = tr.InputTokens + tr.OutputTokens
	tr.Metadata["tokens_measured"] = allTokensKnown
	tr.Metadata["cost_measured"] = allCostsKnown
	tr.Metadata["latency_measured"] = tr.Status == "OK"
	if previewUnchanged != nil && tr.Status == "OK" {
		tr.Metadata["preview_unchanged"] = *previewUnchanged
	}
	if ev := result.Evidence; ev != nil {
		if skill != nil && (triggered || allSelectionsKnown) {
			ev.Triggered = &triggered
		}
		ev.TokensMeasured = allTokensKnown
		ev.LatencyMeasured = tr.Status == "OK"
		ev.CostMeasured = allCostsKnown
	}
	tr.Metadata["messages"] = messages
	result.Observations[0].EndTime = tr.EndedAt
	result.Observations[0].LatencyMs = tr.TotalLatencyMs
	result.Observations[0].Output = tr.Output
	result.Observations[0].Status = tr.Status
	if errMsg, ok := tr.Metadata["error"].(string); ok {
		result.Observations[0].StatusMessage = errMsg
	}
	result.Trace = tr
	return result
}

func invokeTurn(ctx context.Context, target *domain.AgentTarget, item domain.DatasetItem, arm string, skill *domain.SkillAsset, session string, turn int, messages []turnMessage) (turnResult, error) {
	endpoint := strings.TrimSpace(target.EndpointURL)
	if endpoint == "" {
		return turnResult{}, fmt.Errorf("empty target endpoint")
	}
	switch strings.ToUpper(target.Type) {
	case "OPENAI_COMPATIBLE":
		if skill != nil || arm == "baseline" || arm == "candidate" {
			return turnResult{}, fmt.Errorf("Skill experiments require an HTTP_WEBHOOK target")
		}
		raw, err := postTarget(ctx, target, strings.TrimRight(endpoint, "/")+"/chat/completions", map[string]any{"model": target.Model, "messages": messages})
		if err != nil {
			return turnResult{}, err
		}
		var reply struct {
			Choices []struct {
				Message struct {
					Content *string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				Input  *int `json:"prompt_tokens"`
				Output *int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(raw, &reply); err != nil || len(reply.Choices) == 0 || reply.Choices[0].Message.Content == nil {
			return turnResult{}, fmt.Errorf("invalid chat/completions response")
		}
		out := turnResult{output: *reply.Choices[0].Message.Content, tokensIn: reply.Usage.Input, tokensOut: reply.Usage.Output}
		if err := out.validateUsage(); err != nil {
			return turnResult{}, err
		}
		if out.tokensIn != nil && out.tokensOut != nil {
			cost := estimateModelCost(target.Model, *out.tokensIn, *out.tokensOut)
			out.cost = &cost
			out.costEstimated = true
		}
		return out, nil
	case "HTTP_WEBHOOK":
		request := map[string]any{"input": messages[len(messages)-1].Content, "messages": messages, "session_id": session, "turn": turn}
		if data, ok := item.Metadata["target_input"]; ok {
			request["metadata"] = data
		}
		if skill != nil {
			var offered []any
			switch arm {
			case "candidate":
				offered = []any{map[string]any{"id": skill.ID, "slug": skill.Slug, "name": skill.Name, "description": skill.Description,
					"version": skill.Version, "skill_md": skill.SkillMD, "resources": skill.Resources, "required_tools": skill.RequiredTools}}
			case "baseline":
				offered = []any{}
			default:
				return turnResult{}, fmt.Errorf("invalid Skill experiment arm")
			}
			request["skill_eval"] = map[string]any{"arm": arm, "skill_id": skill.ID, "available_skills": offered}
		}
		raw, err := postTarget(ctx, target, endpoint, request)
		if err != nil {
			return turnResult{}, err
		}
		return decodeWebhook(raw)
	default:
		return turnResult{}, fmt.Errorf("unsupported target type %q", target.Type)
	}
}

func postTarget(ctx context.Context, target *domain.AgentTarget, endpoint string, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("invalid target endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	if key, _ := target.Config["api_key"].(string); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("target request did not complete")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("target returned HTTP %d", resp.StatusCode)
	}
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("target response exceeds %d bytes", limit)
	}
	return data, nil
}

func decodeWebhook(raw []byte) (turnResult, error) {
	var reply struct {
		Output           *string           `json:"output"`
		Tools            []json.RawMessage `json:"tools"`
		SelectedSkills   *[]string         `json:"selected_skills"`
		PreviewUnchanged *bool             `json:"preview_unchanged"`
		InputTokens      *int              `json:"input_tokens"`
		OutputTokens     *int              `json:"output_tokens"`
		Cost             *float64          `json:"cost_usd"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Output == nil {
		return turnResult{}, fmt.Errorf("webhook must return a JSON object with a string output")
	}
	result := turnResult{output: *reply.Output, selectedSkills: reply.SelectedSkills, previewUnchanged: reply.PreviewUnchanged, tokensIn: reply.InputTokens, tokensOut: reply.OutputTokens, cost: reply.Cost}
	if err := result.validateUsage(); err != nil {
		return turnResult{}, err
	}
	for i, rawTool := range reply.Tools {
		var t observedTool
		if err := json.Unmarshal(rawTool, &t.Name); err != nil {
			if err = json.Unmarshal(rawTool, &t); err != nil {
				return turnResult{}, fmt.Errorf("invalid tool observation at index %d", i)
			}
		}
		if strings.TrimSpace(t.Name) == "" {
			return turnResult{}, fmt.Errorf("missing tool name at index %d", i)
		}
		if t.Status == "" {
			t.Status = "UNKNOWN"
		}
		result.tools = append(result.tools, t)
	}
	return result, nil
}
func (r turnResult) validateUsage() error {
	if r.tokensIn != nil && *r.tokensIn < 0 || r.tokensOut != nil && *r.tokensOut < 0 || r.cost != nil && *r.cost < 0 {
		return fmt.Errorf("target usage cannot be negative")
	}
	return nil
}

func estimateModelCost(model string, inTok, outTok int) float64 {
	m := strings.ToLower(model)
	if strings.Contains(m, "mini") || strings.Contains(m, "flash") || strings.Contains(m, "deepseek") {
		return float64(inTok)*0.00000015 + float64(outTok)*0.0000006
	}
	return float64(inTok)*0.0000025 + float64(outTok)*0.00001
}
