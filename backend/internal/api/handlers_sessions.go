package api

import (
	"net/http"
	"strconv"
	"strings"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/ingestion"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListSessions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	minTurns, _ := strconv.Atoi(c.DefaultQuery("min_turns", "0"))
	f := domain.SessionFilter{
		ProjectID:    s.projectID(c),
		Search:       c.Query("search"),
		Status:       c.Query("status"),
		AgentVersion: c.Query("agent_version"),
		MinTurns:     minTurns,
		Limit:        limit,
		Offset:       offset,
	}
	if hl := c.Query("has_loop"); hl == "true" || hl == "false" {
		b := hl == "true"
		f.HasLoop = &b
	}
	items, total, err := s.repo.ListSessions(c.Request.Context(), f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.SessionSummary{}
	}
	c.JSON(http.StatusOK, ingestion.Redact(gin.H{"items": items, "total": total}))
}

func (s *Server) handleGetSession(c *gin.Context) {
	sid := strings.TrimSpace(c.Param("sessionId"))
	if sid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}
	detail, err := s.repo.GetSession(c.Request.Context(), s.projectID(c), sid)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	c.JSON(http.StatusOK, ingestion.Redact(detail))
}

func (s *Server) handleEvaluateSession(c *gin.Context) {
	sid := strings.TrimSpace(c.Param("sessionId"))
	detail, err := s.repo.GetSession(c.Request.Context(), s.projectID(c), sid)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	var req struct {
		EvaluatorIDs []string `json:"evaluator_ids"`
	}
	_ = c.ShouldBindJSON(&req)

	var evaluators []*domain.Evaluator
	if len(req.EvaluatorIDs) > 0 {
		for _, eid := range req.EvaluatorIDs {
			if ev, err := s.repo.GetEvaluator(c.Request.Context(), eid); err == nil {
				evaluators = append(evaluators, ev)
			}
		}
	} else {
		allEvs, _ := s.repo.ListEvaluators(c.Request.Context(), s.projectID(c))
		for i := range allEvs {
			if allEvs[i].Enabled {
				evaluators = append(evaluators, &allEvs[i])
			}
		}
	}

	judgeCfg, _ := s.repo.GetJudgeSettings(c.Request.Context())
	totalScores := 0
	passedScores := 0
	for i := range detail.Turns {
		tr := &detail.Turns[i]
		for _, ev := range evaluators {
			sc := s.engine.Evaluate(c.Request.Context(), ev, evaluator.EvalInput{
				ProjectID:    tr.ProjectID,
				Trace:        tr,
				Observations: tr.Observations,
				Input:        tr.Input,
				ActualOutput: tr.Output,
			}, judgeCfg)
			_ = s.repo.SaveScore(c.Request.Context(), &sc)
			totalScores++
			if sc.Passed {
				passedScores++
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"session_id":       sid,
		"turn_count":       len(detail.Turns),
		"evaluated_scores": totalScores,
		"passed_scores":    passedScores,
		"judge_configured": judgeCfg != nil && judgeCfg.APIKey != "",
	})
}
