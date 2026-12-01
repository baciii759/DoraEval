package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"agenteval-platform/internal/domain"
)

func TestOpenStoreRechecksLegacyLoopFlags(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	const tool = "AI gateway HTTP"
	for _, tc := range []struct {
		id, status, firstSpanStatus string
		inputs                      []string
	}{
		{"gateway", "OK", "OK", []string{"", "", ""}},
		{"real-loop", "OK", "OK", []string{"arg", "arg", "arg"}},
		{"incomplete", "OK", "OK", []string{""}},
		{"failed-trace", "ERROR", "OK", []string{"", "", ""}},
		{"failed-span", "OK", "ERROR", []string{"", "", ""}},
	} {
		trace := domain.Trace{ID: tc.id, ProjectID: "p", Status: tc.status, SpanCount: 3, HasLoop: true}
		if err := store.SaveTrace(ctx, &trace); err != nil {
			t.Fatal(err)
		}
		var observations []domain.Observation
		for j, input := range tc.inputs {
			observations = append(observations, domain.Observation{
				ID: fmt.Sprintf("%s-%d", tc.id, j), TraceID: tc.id, ProjectID: "p",
				Type: "TOOL", Name: tool, Input: input, Status: "OK",
			})
		}
		observations[0].Status = tc.firstSpanStatus
		if err := store.SaveObservations(ctx, observations); err != nil {
			t.Fatal(err)
		}
	}

	const oldDigest = "Trace: ...\nLoop Alert: Tool 'AI gateway HTTP' called 3 times with identical arguments\n\n--- Execution Timeline & Call Logs ---\n"
	for _, tc := range []struct {
		id, traceID, source, status, note, digest string
		updated                                   time.Time
	}{
		{"obsolete", "gateway", "LLM_ASSISTED", "OPEN", "", oldDigest, now},
		{"annotated", "gateway", "LLM_ASSISTED", "OPEN", "keep this", oldDigest, now},
		{"reopened", "gateway", "LLM_ASSISTED", "OPEN", "", oldDigest, now.Add(time.Hour)},
		{"resolved", "gateway", "LLM_ASSISTED", "RESOLVED", "", oldDigest, now},
		{"independent", "gateway", "LLM_ASSISTED", "OPEN", "", "no old rule evidence", now},
		{"legitimate", "real-loop", "LLM_ASSISTED", "OPEN", "", oldDigest, now},
		{"trace-error-llm", "failed-trace", "LLM_ASSISTED", "OPEN", "", oldDigest, now},
		{"span-error-llm", "failed-span", "LLM_ASSISTED", "OPEN", "", oldDigest, now},
		{"span-error-rule", "failed-span", "RULE_ENGINE", "OPEN", "", oldDigest, now},
	} {
		diag := domain.TraceDiagnosis{
			ID: tc.id, ProjectID: "p", TraceID: tc.traceID, AnalysisSource: tc.source,
			Category: "LOOP_STUCK", Summary: "original report", Status: tc.status, Note: tc.note,
			LogDigest: tc.digest, CreatedAt: now, UpdatedAt: tc.updated,
		}
		if err := store.SaveTraceDiagnosis(ctx, &diag); err != nil {
			t.Fatal(err)
		}
	}
	// The old release never set a schema version.
	if _, err := store.db.Exec("PRAGMA user_version = 0"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for id, want := range map[string]bool{
		"gateway": false, "real-loop": true, "incomplete": true,
		"failed-trace": false, "failed-span": false,
	} {
		trace, err := store.GetTrace(ctx, id)
		if err != nil || trace.HasLoop != want {
			t.Fatalf("trace %s: got %+v, %v, want has_loop=%v", id, trace, err, want)
		}
	}
	for id, want := range map[string]string{
		"obsolete": "IGNORED", "annotated": "OPEN", "reopened": "OPEN",
		"resolved": "RESOLVED", "independent": "OPEN", "legitimate": "OPEN",
		"trace-error-llm": "OPEN", "span-error-llm": "OPEN", "span-error-rule": "IGNORED",
	} {
		diag, err := store.GetTraceDiagnosis(ctx, id)
		if err != nil || diag.Status != want || diag.Summary != "original report" {
			t.Fatalf("diagnosis %s: got %+v, %v, want %s with original content", id, diag, err, want)
		}
	}
}
