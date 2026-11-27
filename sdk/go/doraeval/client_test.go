package doraeval_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/baciii759/DoraEval/sdk/go/doraeval"
)

func TestGoSDKHostingAndTraceUpload(t *testing.T) {
	otlpReceived := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/prompts/by-slug/sys":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "prm_1", "name": "Sys", "slug": "sys", "active_version": 1, "content": "Hello Go Agent",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/skills/by-slug/ops/raw":
			_, _ = w.Write([]byte("---\nname: ops\n---\n# Ops Skill"))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/skills/by-slug/ops":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "sk_1", "name": "Ops", "slug": "ops", "skill_md": "# Ops Skill",
				"resources": map[string]string{"scripts/check.sh": "echo ok"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/registry/bundle":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"prompt":     map[string]any{"id": "prm_1", "slug": "sys", "active_content": "Hello Go Agent"},
				"skills":     []any{},
				"mcpServers": map[string]any{"db": map[string]any{"type": "streamable_http", "url": "https://db.example.com"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/traces":
			otlpReceived++
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "accepted"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := doraeval.NewClient(doraeval.Options{
		BaseURL:      srv.URL,
		ServiceName:  "go-test-agent",
		AgentVersion: "v1.0",
	})

	ctx := context.Background()
	p, err := client.GetPrompt(ctx, "sys", nil)
	if err != nil || p.Content != "Hello Go Agent" {
		t.Fatalf("GetPrompt failed: %+v %v", p, err)
	}

	tmpDir := t.TempDir()
	files, err := client.SyncSkillsToDir(ctx, []string{"ops"}, tmpDir)
	if err != nil || len(files) != 2 {
		t.Fatalf("SyncSkillsToDir failed: %v %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "ops", "SKILL.md")); err != nil {
		t.Fatalf("expected SKILL.md to exist: %v", err)
	}

	bundle, err := client.LoadBundle(ctx, doraeval.BundleRequest{PromptSlug: "sys", MCPSlugs: []string{"db"}})
	if err != nil || bundle.Prompt == nil || len(bundle.MCPServers) != 1 {
		t.Fatalf("LoadBundle failed: %+v %v", bundle, err)
	}

	tr := client.StartTrace("BillingAgent", "query bill")
	sp := tr.StartSpan(doraeval.SpanTool, "query_bill", `{"month":"2026-11"}`)
	sp.End(`{"amount":100}`, nil)
	if err := tr.Flush(ctx, "Bill is 100", nil); err != nil {
		t.Fatalf("Trace Flush failed: %v", err)
	}
	if otlpReceived != 1 {
		t.Fatalf("expected 1 OTLP trace uploaded, got %d", otlpReceived)
	}
}
