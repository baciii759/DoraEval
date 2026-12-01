package ingestion

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"agenteval-platform/internal/domain"
)

func TestFolioPlanningAndFinalAnswerHaveNoLoop(t *testing.T) {
	var request OTLPTraceRequest
	if err := json.Unmarshal([]byte(`{"resourceSpans":[{"scopeSpans":[{}]}]}`), &request); err != nil {
		t.Fatal(err)
	}
	scope := &request.ResourceSpans[0].ScopeSpans[0]
	addSpan := func(id, parent, kind, name, input, callRequest string) {
		start := len(scope.Spans) + 1
		span := OTLPSpan{TraceID: "folio", SpanID: id, ParentSpanID: parent, Name: name, StartTimeUnixNano: start, EndTimeUnixNano: start + 1}
		for key, value := range map[string]string{"openinference.span.kind": kind, "input.value": input, "doraeval.call.request": callRequest} {
			if value != "" {
				kv := OTLPKeyValue{Key: key}
				kv.Value.StringValue = &value
				span.Attributes = append(span.Attributes, kv)
			}
		}
		scope.Spans = append(scope.Spans, span)
	}
	addSpan("agent", "", "AGENT", "FolioReaderAgent", "retry Context7", "")
	for round, modelCall := range []string{"plan MCP tool call", "plan MCP tool call", "chat gpt-6.2-astra"} {
		model := fmt.Sprintf("model-%d", round)
		prompt := fmt.Sprintf("prompt %d", round)
		addSpan("count-"+model, "agent", "TOOL", "count model input tokens", prompt, "")
		addSpan(model, "agent", "LLM", modelCall, prompt, "")
		addSpan("gateway-"+model, model, "TOOL", "AI gateway HTTP", "", fmt.Sprintf(`{"method":"POST","bodyHash":"hash-%d"}`, round))
		addSpan("provider-"+model, "gateway-"+model, "TOOL", "provider HTTP", "", fmt.Sprintf(`{"payload":{"prompt":%q}}`, prompt))
		if round == 0 {
			addSpan("resolve", "agent", "TOOL", "MCP Context7 / resolve-library-id", `{"libraryName":"react"}`, "")
		}
	}

	traces, spans := ParseOTLP("project", &request)
	if len(traces) != 1 || traces[0].HasLoop {
		t.Fatalf("unexpected ingested traces: %+v", traces)
	}
	assertNoLoopInGraph(t, BuildTraceGraph("folio", spans))
}

func TestSameToolWithDifferentArgumentsAndMissingInputs(t *testing.T) {
	for _, inputs := range [][]string{{"page 1", "page 2", "page 3"}, {"", "  ", ""}, {"page 1", "page 1"}} {
		var spans []domain.Observation
		for i, input := range inputs {
			spans = append(spans, domain.Observation{ID: fmt.Sprint(i), Type: "TOOL", Name: "lookup", Input: input})
		}
		assertNoLoopInGraph(t, BuildTraceGraph("lookup", spans))
	}
}

func assertNoLoopInGraph(t *testing.T, graph domain.TraceGraph) {
	t.Helper()
	if graph.HasLoop || graph.LoopDetail != "" {
		t.Errorf("graph reported a loop: %q", graph.LoopDetail)
	}
	for _, node := range graph.Nodes {
		if node.IsLoop {
			t.Errorf("unexpected loop node %s", node.ID)
		}
	}
	for _, edge := range graph.Edges {
		if edge.IsLoop {
			t.Errorf("unexpected loop edge %s -> %s", edge.Source, edge.Target)
		}
	}
}

func TestLoopGraphUsesSpansWithMatchingArguments(t *testing.T) {
	var spans []domain.Observation
	for i, input := range []string{"other", "{}", " {} ", "{}", "progress"} {
		spans = append(spans, domain.Observation{
			ID: fmt.Sprint(i), Type: "TOOL", Name: "lookup", Input: input, StartTime: time.Unix(int64(i), 0),
		})
	}
	graph := BuildTraceGraph("loop", spans)
	if !graph.HasLoop || graph.LoopDetail == "" {
		t.Fatalf("missing loop diagnosis: %+v", graph)
	}
	isDecoy := func(id string) bool { return id == "0" || id == "4" }
	for _, node := range graph.Nodes {
		if node.IsLoop == isDecoy(node.ID) {
			t.Errorf("unexpected loop marker on call %s: %v", node.ID, node.IsLoop)
		}
	}
	foundBackEdge := false
	for _, edge := range graph.Edges {
		if edge.IsLoop {
			if isDecoy(edge.Source) || isDecoy(edge.Target) {
				t.Errorf("flagged unrelated edge %s -> %s", edge.Source, edge.Target)
			}
			if edge.Source == "3" && edge.Target == "1" {
				foundBackEdge = true
			}
		}
	}
	if !foundBackEdge {
		t.Errorf("missing loop edge from third to first matching call: %+v", graph.Edges)
	}
}

func TestInterleavedIdenticalToolCallsStillDetectLoop(t *testing.T) {
	var spans []domain.Observation
	for i := 0; i < 3; i++ {
		spans = append(spans,
			domain.Observation{ID: fmt.Sprintf("a%d", i), Type: "TOOL", Name: "lookup", Input: "same query"},
			domain.Observation{ID: fmt.Sprintf("b%d", i), Type: "TOOL", Name: "validate", Input: "same result"},
		)
	}
	if detected, detail := DetectLoop(spans); !detected {
		t.Errorf("alternating repeated tool calls missed: %q", detail)
	}
}
