package ingestion

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"github.com/google/uuid"
)

// OTLPTraceRequest models the standard OpenTelemetry OTLP/HTTP JSON payload (POST /v1/traces).
type OTLPTraceRequest struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []OTLPKeyValue `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Scope struct {
				Name string `json:"name"`
			} `json:"scope"`
			Spans []OTLPSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type OTLPSpan struct {
	TraceID           string         `json:"traceId"`
	SpanID            string         `json:"spanId"`
	ParentSpanID      string         `json:"parentSpanId"`
	Name              string         `json:"name"`
	StartTimeUnixNano any            `json:"startTimeUnixNano"`
	EndTimeUnixNano   any            `json:"endTimeUnixNano"`
	Attributes        []OTLPKeyValue `json:"attributes"`
	Events            []struct {
		Name         string         `json:"name"`
		TimeUnixNano any            `json:"timeUnixNano"`
		Attributes   []OTLPKeyValue `json:"attributes"`
	} `json:"events"`
	Status struct {
		Code    int    `json:"code"` // 0=UNSET, 1=OK, 2=ERROR
		Message string `json:"message"`
	} `json:"status"`
}

type OTLPKeyValue struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string  `json:"stringValue,omitempty"`
		IntValue    any      `json:"intValue,omitempty"`
		DoubleValue *float64 `json:"doubleValue,omitempty"`
		BoolValue   *bool    `json:"boolValue,omitempty"`
	} `json:"value"`
}

func attrsToMap(kvs []OTLPKeyValue) map[string]any {
	m := make(map[string]any, len(kvs))
	for _, kv := range kvs {
		switch {
		case kv.Value.StringValue != nil:
			m[kv.Key] = *kv.Value.StringValue
		case kv.Value.DoubleValue != nil:
			m[kv.Key] = *kv.Value.DoubleValue
		case kv.Value.BoolValue != nil:
			m[kv.Key] = *kv.Value.BoolValue
		case kv.Value.IntValue != nil:
			m[kv.Key] = parseInt64(kv.Value.IntValue)
		}
	}

	for key, value := range m {
		if strings.HasPrefix(key, "doraeval.") {
			if text, ok := value.(string); ok && (strings.HasPrefix(strings.TrimSpace(text), "{") || strings.HasPrefix(strings.TrimSpace(text), "[")) {
				var structured any
				if json.Unmarshal([]byte(fmt.Sprint(value)), &structured) == nil {
					m[key] = structured
				}
			}
		}
	}
	return Redact(m).(map[string]any)
}

func parseInt64(v any) int64 {
	switch val := v.(type) {
	case float64:
		return int64(val)
	case int64:
		return val
	case int:
		return int64(val)
	case string:
		n, _ := strconv.ParseInt(val, 10, 64)
		return n
	default:
		return 0
	}
}

func parseNanoTime(v any) time.Time {
	ns := parseInt64(v)
	if ns <= 0 {
		return time.Now().UTC()
	}
	return time.Unix(0, ns).UTC()
}

func attrString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			s := fmt.Sprintf("%v", v)
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func attrInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return int(parseInt64(v))
		}
	}
	return 0
}

func inferSpanType(spanName string, attrs map[string]any) string {
	if oi := strings.ToUpper(attrString(attrs, "openinference.span.kind")); oi != "" {
		switch oi {
		case "AGENT", "LLM", "TOOL", "RETRIEVER", "GUARDRAIL":
			return oi
		case "CHAIN":
			return "PLAN"
		}
	}
	op := strings.ToLower(attrString(attrs, "gen_ai.operation.name"))
	switch op {
	case "invoke_agent", "create_agent":
		return "AGENT"
	case "chat", "text_completion", "embeddings":
		return "LLM"
	case "execute_tool":
		return "TOOL"
	}
	ln := strings.ToLower(spanName)
	switch {
	case strings.Contains(ln, "tool") || attrString(attrs, "gen_ai.tool.name") != "":
		return "TOOL"
	case strings.Contains(ln, "retriev") || strings.Contains(ln, "search_kb"):
		return "RETRIEVER"
	case strings.Contains(ln, "guard") || strings.Contains(ln, "safety"):
		return "GUARDRAIL"
	case strings.Contains(ln, "plan"):
		return "PLAN"
	case strings.Contains(ln, "chat") || strings.Contains(ln, "llm") || attrString(attrs, "gen_ai.request.model") != "":
		return "LLM"
	default:
		return "AGENT"
	}
}

func estimateCostUSD(model string, inTok, outTok int) float64 {
	m := strings.ToLower(model)
	inRate, outRate := 0.0005, 0.0015 // per 1k tokens default
	switch {
	case strings.Contains(m, "gpt-4o-mini") || strings.Contains(m, "flash") || strings.Contains(m, "deepseek"):
		inRate, outRate = 0.00015, 0.0006
	case strings.Contains(m, "gpt-4o") || strings.Contains(m, "claude-3.5") || strings.Contains(m, "sonnet"):
		inRate, outRate = 0.0025, 0.010
	case strings.Contains(m, "opus") || strings.Contains(m, "o1"):
		inRate, outRate = 0.015, 0.060
	}
	return (float64(inTok)/1000.0)*inRate + (float64(outTok)/1000.0)*outRate
}

// ParseOTLP converts an OTLP/HTTP JSON request into normalized Traces and Observations.
func ParseOTLP(projectID string, req *OTLPTraceRequest) ([]domain.Trace, []domain.Observation) {
	traceObsMap := map[string][]domain.Observation{}
	traceMetaMap := map[string]map[string]any{}
	traceServiceMap := map[string]string{}
	traceVersionMap := map[string]string{}

	for _, rs := range req.ResourceSpans {
		resAttrs := attrsToMap(rs.Resource.Attributes)
		svcName := attrString(resAttrs, "service.name")
		svcVer := attrString(resAttrs, "service.version", "agent.version")
		for _, ss := range rs.ScopeSpans {
			for _, sp := range ss.Spans {
				tid := sp.TraceID
				if tid == "" {
					tid = "tr_" + uuid.NewString()[:8]
				}
				sid := sp.SpanID
				if sid == "" {
					sid = "sp_" + uuid.NewString()[:8]
				}
				attrs := attrsToMap(sp.Attributes)
				if len(sp.Events) > 0 {
					events := []any{}
					for _, event := range sp.Events {
						detail := attrsToMap(event.Attributes)
						events = append(events, map[string]any{"name": event.Name, "time": parseNanoTime(event.TimeUnixNano), "attributes": detail})
						if event.Name == "exception" && attrs["doraeval.error"] == nil {
							attrs["doraeval.error"] = map[string]any{"type": detail["exception.type"], "message": detail["exception.message"], "stacktrace": detail["exception.stacktrace"]}
						}
					}
					attrs["otel.events"] = events
				}
				st := parseNanoTime(sp.StartTimeUnixNano)
				et := parseNanoTime(sp.EndTimeUnixNano)
				lat := et.Sub(st).Milliseconds()
				if lat < 0 {
					lat = 0
				}
				status := "OK"
				if sp.Status.Code == 2 {
					status = "ERROR"
				}
				inTok := attrInt(attrs, "gen_ai.usage.input_tokens", "llm.token_count.prompt")
				outTok := attrInt(attrs, "gen_ai.usage.output_tokens", "llm.token_count.completion")
				model := attrString(attrs, "gen_ai.request.model", "gen_ai.response.model", "llm.model_name")
				provider := attrString(attrs, "gen_ai.provider.name", "gen_ai.system")
				spanType := inferSpanType(sp.Name, attrs)
				displayName := sp.Name
				if spanType == "TOOL" {
					if tn := attrString(attrs, "gen_ai.tool.name", "tool.name"); tn != "" {
						displayName = tn
					}
				}
				obs := domain.Observation{
					ID:                  sid,
					TraceID:             tid,
					ParentObservationID: sp.ParentSpanID,
					ProjectID:           projectID,
					Type:                spanType,
					Name:                displayName,
					Model:               model,
					Provider:            provider,
					Input:               attrString(attrs, "input.value", "gen_ai.prompt", "tool.parameters"),
					Output:              attrString(attrs, "output.value", "gen_ai.completion", "tool.output"),
					Attributes:          attrs,
					Status:              status,
					StatusMessage:       RedactText(sp.Status.Message),
					StartTime:           st,
					EndTime:             et,
					LatencyMs:           lat,
					InputTokens:         inTok,
					OutputTokens:        outTok,
					CostUSD:             estimateCostUSD(model, inTok, outTok),
				}
				traceObsMap[tid] = append(traceObsMap[tid], obs)
				if _, exists := traceMetaMap[tid]; !exists {
					copy := map[string]any{}
					for key, value := range resAttrs {
						copy[key] = value
					}
					traceMetaMap[tid] = copy
				}
				if svcName != "" {
					traceServiceMap[tid] = svcName
				}
				if svcVer != "" {
					traceVersionMap[tid] = svcVer
				}
			}
		}
	}

	var traces []domain.Trace
	var allObs []domain.Observation
	for tid, obsList := range traceObsMap {
		sort.Slice(obsList, func(i, j int) bool {
			return obsList[i].StartTime.Before(obsList[j].StartTime)
		})
		root := obsList[0]
		for _, o := range obsList {
			if o.ParentObservationID == "" {
				root = o
				break
			}
		}
		minStart := obsList[0].StartTime
		maxEnd := obsList[0].EndTime
		var inTok, outTok, toolCount int
		var totalCost float64
		status := "OK"
		for _, o := range obsList {
			if o.StartTime.Before(minStart) {
				minStart = o.StartTime
			}
			if o.EndTime.After(maxEnd) {
				maxEnd = o.EndTime
			}
			inTok += o.InputTokens
			outTok += o.OutputTokens
			totalCost += o.CostUSD
			if o.Type == "TOOL" {
				toolCount++
			}
			if o.Status == "ERROR" {
				status = "ERROR"
			}
		}
		hasLoop, _ := DetectLoop(obsList)
		agentVer := traceVersionMap[tid]
		if agentVer == "" {
			agentVer = traceServiceMap[tid]
		}
		if agentVer == "" {
			agentVer = "otel-agent"
		}
		for key, value := range root.Attributes {
			if key != "input.value" && key != "output.value" && !strings.HasPrefix(key, "doraeval.call.") && key != "doraeval.events" && key != "doraeval.error" {
				traceMetaMap[tid][key] = value
			}
		}
		tr := domain.Trace{
			ID:             tid,
			ProjectID:      projectID,
			SessionID:      attrString(root.Attributes, "session.id", "gen_ai.conversation.id"),
			UserID:         attrString(root.Attributes, "user.id"),
			Name:           root.Name,
			Status:         status,
			Input:          root.Input,
			Output:         root.Output,
			Metadata:       traceMetaMap[tid],
			Tags:           []string{"otlp", "gen_ai"},
			TotalLatencyMs: maxEnd.Sub(minStart).Milliseconds(),
			InputTokens:    inTok,
			OutputTokens:   outTok,
			TotalTokens:    inTok + outTok,
			TotalCostUSD:   totalCost,
			SpanCount:      len(obsList),
			ToolCallCount:  toolCount,
			HasLoop:        hasLoop,
			AgentVersion:   agentVer,
			Release:        "otel-live",
			StartedAt:      minStart,
			EndedAt:        maxEnd,
		}
		traces = append(traces, tr)
		allObs = append(allObs, obsList...)
	}
	return traces, allObs
}

// findToolLoops groups observation indices by tool name and recorded arguments.
// Return groups in the order in which they first reach the alert threshold.
func findToolLoops(obs []domain.Observation) ([][]int, string) {
	type signature struct{ name, input string }
	calls := make(map[signature][]int)
	var matched []signature
	for i, o := range obs {
		if o.Type != "TOOL" || strings.TrimSpace(o.Name) == "" {
			continue
		}
		input := strings.TrimSpace(o.Input)
		if input == "" {
			continue // Missing arguments cannot establish that two calls were identical.
		}
		key := signature{o.Name, input}
		calls[key] = append(calls[key], i)
		if len(calls[key]) == 3 {
			matched = append(matched, key)
		}
	}
	if len(matched) == 0 {
		return nil, ""
	}
	groups := make([][]int, 0, len(matched))
	for _, key := range matched {
		groups = append(groups, calls[key])
	}
	return groups, fmt.Sprintf("Tool '%s' called %d times with identical arguments", matched[0].name, len(groups[0]))
}

// DetectLoop reports repeated tool calls with identical recorded arguments.
func DetectLoop(obs []domain.Observation) (bool, string) {
	groups, detail := findToolLoops(obs)
	return len(groups) > 0, detail
}

// BuildTraceGraph constructs an interactive Vue Flow DAG with automatic loop edge detection.
func BuildTraceGraph(traceID string, obs []domain.Observation) domain.TraceGraph {
	sorted := append([]domain.Observation(nil), obs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].StartTime.Before(sorted[j].StartTime)
	})
	loopGroups, loopDetail := findToolLoops(sorted)

	nodes := make([]domain.GraphNode, 0, len(sorted))
	edges := make([]domain.GraphEdge, 0, len(sorted))

	for i, o := range sorted {
		col := i % 3
		row := i / 3
		x := 60 + col*290
		if row%2 == 1 {
			// Snake layout for readable horizontal flow
			x = 60 + (2-col)*290
		}
		y := 50 + row*150
		nodes = append(nodes, domain.GraphNode{
			ID:        o.ID,
			Label:     o.Name,
			Type:      o.Type,
			Status:    o.Status,
			LatencyMs: o.LatencyMs,
			Tokens:    o.InputTokens + o.OutputTokens,
			Model:     o.Model,
			X:         x,
			Y:         y,
		})

		if i > 0 {
			prev := sorted[i-1]
			edges = append(edges, domain.GraphEdge{
				ID:       fmt.Sprintf("e_%d_%s_%s", i, prev.ID, o.ID),
				Source:   prev.ID,
				Target:   o.ID,
				Label:    fmt.Sprintf("step %d", i),
				Animated: o.Status == "ERROR",
			})
		}
	}

	for _, group := range loopGroups {
		for k, i := range group {
			nodes[i].IsLoop = true
			if k > 0 && group[k-1] == i-1 {
				// Step edge i-1 connects observations i-1 and i.
				edges[i-1].IsLoop = true
				edges[i-1].Animated = true
			}
		}
		first, last := nodes[group[0]].ID, nodes[group[len(group)-1]].ID
		edges = append(edges, domain.GraphEdge{
			ID:       fmt.Sprintf("loop_%s_%s", last, first),
			Source:   last,
			Target:   first,
			Label:    "LOOP DETECTED!",
			IsLoop:   true,
			Animated: true,
		})
	}

	return domain.TraceGraph{
		TraceID:    traceID,
		HasLoop:    len(loopGroups) > 0,
		LoopDetail: loopDetail,
		Nodes:      nodes,
		Edges:      edges,
	}
}
