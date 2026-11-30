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
func (s *Server) isDuplicateTrace(ctx context.Context, trace *domain.Trace, signature string) bool {
	previous, err := s.repo.GetTrace(ctx, trace.ID)
	return err == nil && previous.ProjectID == trace.ProjectID && previous.Metadata["ingest.signature"] == signature
}
