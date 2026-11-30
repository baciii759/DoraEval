package doraeval

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type providerFailure struct{}

func (providerFailure) Error() string { return "provider refused request" }
func (providerFailure) Diagnostics() any {
	return map[string]any{"httpStatus": 429, "requestId": "req-test", "response": map[string]any{"message": "quota exceeded", "api_key": "private-key"}}
}
func TestStructuredDiagnosticsPreserveLongCallsAndRedactSecrets(t *testing.T) {
	for _, transport := range []Transport{TransportOTLP, TransportBatch} {
		t.Run(string(transport), func(t *testing.T) {
			var payload string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var value any
				if json.NewDecoder(r.Body).Decode(&value) != nil {
					t.Error("invalid upload")
				}
				body, _ := json.Marshal(value)
				payload = string(body)
				w.Write([]byte(`{}`))
			}))
			defer server.Close()
			client := NewClient(Options{BaseURL: server.URL, Transport: transport})
			trace := client.StartTrace("failed workflow", "question")
			trace.Attributes["folio.turn_id"] = "turn-test"
			parent := trace.StartSpan(SpanLLM, "answer", "input")
			child := trace.StartChildSpan(parent.ID, SpanTool, "provider http", "request")
			child.SetRequest(map[string]any{"instructions": strings.Repeat("long context ", 15000), "headers": map[string]any{"Authorization": "Bearer should-not-leak"}, "nested": map[string]any{"password": "private-password"}})
			child.SetResponse(map[string]any{"status": 429, "requestId": "req-test"})
			child.End("", providerFailure{})
			parent.End("partial output", errors.New("request failed"))
			if err := trace.Flush(context.Background(), "", providerFailure{}); err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"should-not-leak", "private-password", "private-key"} {
				if strings.Contains(payload, secret) {
					t.Fatal("secret in upload", secret)
				}
			}
			for _, required := range []string{"httpStatus", "quota exceeded", "req-test", "folio.turn_id", strings.Repeat("long context ", 10000), parent.ID} {
				if !strings.Contains(payload, required) {
					t.Fatal("missing complete diagnostics", required[:min(30, len(required))])
				}
			}
		})
	}
}
func TestTraceLogRetrievalUsesProjectAndTurnFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("project_id") != "project-test" {
			t.Error("missing project filter")
		}
		if strings.HasSuffix(r.URL.Path, "/logs") {
			w.Write([]byte(`{"trace":{"id":"tr_test"},"entries":[{"id":"sp_test","status":"ERROR","attributes":{"doraeval.error":{"message":"timeout"}}}]}`))
			return
		}
		if r.URL.Query().Get("turn_id") != "turn-test" || r.URL.Query().Get("session_id") != "session-test" {
			t.Error("missing turn or session filter")
		}
		w.Write([]byte(`{"items":[{"id":"tr_test"}],"total":1}`))
	}))
	defer server.Close()
	client := NewClient(Options{BaseURL: server.URL, ProjectID: "project-test"})
	page, err := client.ListTraces(context.Background(), TraceQuery{TurnID: "turn-test", SessionID: "session-test"})
	if err != nil || page.Total != 1 {
		t.Fatal(page, err)
	}
	logs, err := client.GetTraceLogs(context.Background(), page.Items[0].ID)
	if err != nil || len(logs.Entries) != 1 || logs.Entries[0].Status != "ERROR" {
		t.Fatal(logs, err)
	}
}
