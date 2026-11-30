package api

import (
	"net/http"
	"sort"

	"agenteval-platform/internal/ingestion"
	"github.com/gin-gonic/gin"
)

// Logs are a view over immutable recorded observations, not a second log store.
func (s *Server) handleGetTraceLogs(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	trace, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil || trace.ProjectID != s.projectID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	entries := trace.Observations
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].StartTime.Before(entries[j].StartTime) })
	trace.Observations = nil
	c.JSON(http.StatusOK, ingestion.Redact(gin.H{"trace": trace, "entries": entries}))
}
