package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"agenteval-platform/internal/domain"
)

func traceSignature(trace domain.Trace, observations []domain.Observation) string {
	trace.Observations = nil
	trace.Scores = nil
	metadata := map[string]any{}
	for key, value := range trace.Metadata {
		if key != "ingest.signature" {
			metadata[key] = value
		}
	}
	trace.Metadata = metadata
	encoded, _ := json.Marshal(struct {
		Trace        domain.Trace
		Observations []domain.Observation
	}{trace, observations})
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:])
}

func (s *Server) storedTraceSignature(ctx context.Context, trace *domain.Trace) string {
	previous, err := s.repo.GetTrace(ctx, trace.ID)
	if err != nil || previous.ProjectID != trace.ProjectID {
		return ""
	}
	signature, _ := previous.Metadata["ingest.signature"].(string)
	return signature
}

func matchesOTLPSignature(stored, current string, trace domain.Trace, observations []domain.Observation) bool {
	if stored == current {
		return true
	}
	if stored == "" || trace.HasLoop {
		return false
	}
	// OTLP signatures written before the loop fix can contain a false-positive flag.
	trace.HasLoop = true
	return stored == traceSignature(trace, observations)
}
