package ingestion

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOTLPExceptionEventsPreserveStackAndRedactCredentials(t *testing.T) {
	var request OTLPTraceRequest
	err := json.Unmarshal([]byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"trace","spanId":"span","name":"provider","startTimeUnixNano":"1700000000000000000","endTimeUnixNano":"1700000001000000000","status":{"code":2},"events":[{"name":"exception","timeUnixNano":"1700000000000000000","attributes":[{"key":"exception.type","value":{"stringValue":"HTTPError"}},{"key":"exception.message","value":{"stringValue":"429"}},{"key":"exception.stacktrace","value":{"stringValue":"caller -> provider api_key=private-key"}}]}]}]}]}]}`), &request)
	if err != nil {
		t.Fatal(err)
	}
	_, spans := ParseOTLP("test", &request)
	if len(spans) != 1 {
		t.Fatal("missing span")
	}
	detail := spans[0].Attributes["doraeval.error"].(map[string]any)
	if detail["type"] != "HTTPError" || !strings.Contains(detail["stacktrace"].(string), "caller -> provider") || strings.Contains(detail["stacktrace"].(string), "private-key") {
		t.Fatal(detail)
	}
	if spans[0].Attributes["otel.events"] == nil {
		t.Fatal("missing exception events")
	}
}
