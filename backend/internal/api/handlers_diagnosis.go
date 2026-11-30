package api

import (
	"net/http"
	"strconv"
	"strings"

	"agenteval-platform/internal/diagnosis"
	"agenteval-platform/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleDiagnoseTrace(c *gin.Context) {
	trace, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil || trace.ProjectID != s.projectID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	var req struct {
		Mode         string `json:"mode"`
		ExtraContext string `json:"extra_context"`
	}
	_ = c.ShouldBindJSON(&req)

	judgeCfg, _ := s.repo.GetJudgeSettings(c.Request.Context())
	diag := s.diagEngine.Diagnose(c.Request.Context(), trace, trace.Observations, judgeCfg, diagnosis.Options{
		Mode:         req.Mode,
		ExtraContext: req.ExtraContext,
	})
	if err := s.repo.SaveTraceDiagnosis(c.Request.Context(), diag); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save diagnosis: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, diag)
}

func (s *Server) handleListTraceDiagnosesByTrace(c *gin.Context) {
	trace, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil || trace.ProjectID != s.projectID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	items, err := s.repo.ListTraceDiagnosesByTrace(c.Request.Context(), trace.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.TraceDiagnosis{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (s *Server) handleListDiagnoses(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	filter := domain.DiagnosisFilter{
		ProjectID: s.projectID(c),
		TraceID:   strings.TrimSpace(c.Query("trace_id")),
		Status:    strings.ToUpper(strings.TrimSpace(c.Query("status"))),
		Category:  strings.ToUpper(strings.TrimSpace(c.Query("category"))),
		Severity:  strings.ToUpper(strings.TrimSpace(c.Query("severity"))),
		Search:    strings.TrimSpace(c.Query("search")),
		Limit:     limit,
	}
	items, err := s.repo.ListTraceDiagnoses(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.TraceDiagnosis{}
	}
	var openCount, resolvedCount, criticalCount, llmCount int
	for _, it := range items {
		if it.Status == "OPEN" {
			openCount++
		} else if it.Status == "RESOLVED" {
			resolvedCount++
		}
		if it.Severity == "CRITICAL" {
			criticalCount++
		}
		if it.AnalysisSource == "LLM_ASSISTED" {
			llmCount++
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"items":          items,
		"total":          len(items),
		"open_count":     openCount,
		"resolved_count": resolvedCount,
		"critical_count": criticalCount,
		"llm_count":      llmCount,
	})
}

func (s *Server) handleUpdateDiagnosis(c *gin.Context) {
	existing, err := s.repo.GetTraceDiagnosis(c.Request.Context(), c.Param("id"))
	if err != nil || existing.ProjectID != s.projectID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "diagnosis record not found"})
		return
	}
	var req struct {
		Status *string `json:"status"`
		Note   *string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.Status))
		switch st {
		case "OPEN", "RESOLVED", "IGNORED":
			existing.Status = st
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status, expected OPEN|RESOLVED|IGNORED"})
			return
		}
	}
	if req.Note != nil {
		existing.Note = strings.TrimSpace(*req.Note)
	}
	if err := s.repo.UpdateTraceDiagnosis(c.Request.Context(), existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, existing)
}

func (s *Server) handleDeleteDiagnosis(c *gin.Context) {
	existing, err := s.repo.GetTraceDiagnosis(c.Request.Context(), c.Param("id"))
	if err != nil || existing.ProjectID != s.projectID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "diagnosis record not found"})
		return
	}
	if err := s.repo.DeleteTraceDiagnosis(c.Request.Context(), existing.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true, "id": existing.ID})
}
