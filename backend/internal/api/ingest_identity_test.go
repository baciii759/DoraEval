package api

import (
	"testing"

	"agenteval-platform/internal/domain"
)

func TestOTLPRetryMatchesSignatureBeforeLoopCorrection(t *testing.T) {
	trace := domain.Trace{ID: "trace", HasLoop: true}
	spans := []domain.Observation{{ID: "gateway", Type: "TOOL", Name: "AI gateway HTTP"}}
	stored := traceSignature(trace, spans)
	trace.HasLoop = false
	if !matchesOTLPSignature(stored, traceSignature(trace, spans), trace, spans) {
		t.Fatal("an identical OTLP retry must not repeat online evaluations after the loop correction")
	}
	spans[0].Output = "updated response"
	if matchesOTLPSignature(stored, traceSignature(trace, spans), trace, spans) {
		t.Fatal("a changed observation must still be ingested")
	}
}
