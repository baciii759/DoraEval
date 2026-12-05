package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agenteval-platform/internal/diagnosis"
	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/ingestion"
	"agenteval-platform/internal/runner"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Server struct {
	repo       domain.Repository
	engine     *evaluator.Engine
	diagEngine *diagnosis.Engine
	expRunner  *runner.ExperimentRunner
	staticDir  string
}

func NewServer(repo domain.Repository, engine *evaluator.Engine, expRunner *runner.ExperimentRunner, staticDir string) *Server {
	return &Server{
		repo:       repo,
		engine:     engine,
		diagEngine: diagnosis.NewEngine(),
		expRunner:  expRunner,
		staticDir:  staticDir,
	}
}

func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "doraeval", "mascot": "EvalCat"})
	})

	// Standard OpenTelemetry OTLP/HTTP JSON endpoint
	r.POST("/v1/traces", s.handleOTLPIngest)

	api := r.Group("/api/v1")
	{
		api.GET("/projects", s.handleListProjects)
		api.POST("/ingest/batch", s.handleBatchIngest)

		// Traces
		api.GET("/traces", s.handleListTraces)
		api.GET("/traces/:id", s.handleGetTrace)
		api.GET("/traces/:id/graph", s.handleGetTraceGraph)
		api.GET("/traces/:id/logs", s.handleGetTraceLogs)
		api.POST("/traces/:id/promote", s.handlePromoteTrace)
		api.POST("/traces/:id/evaluate", s.handleEvaluateTrace)
		api.POST("/traces/:id/diagnose", s.handleDiagnoseTrace)
		api.GET("/traces/:id/diagnoses", s.handleListTraceDiagnosesByTrace)

		// Multi-Turn Sessions Aggregation
		api.GET("/sessions", s.handleListSessions)
		api.GET("/sessions/:sessionId", s.handleGetSession)
		api.POST("/sessions/:sessionId/evaluate", s.handleEvaluateSession)

		// Saved Error Trace Diagnoses
		api.GET("/diagnoses", s.handleListDiagnoses)
		api.PATCH("/diagnoses/:id", s.handleUpdateDiagnosis)
		api.DELETE("/diagnoses/:id", s.handleDeleteDiagnosis)

		// Datasets
		api.GET("/datasets", s.handleListDatasets)
		api.POST("/datasets", s.handleCreateDataset)
		api.GET("/datasets/:id", s.handleGetDataset)
		api.DELETE("/datasets/:id", s.handleDeleteDataset)
		api.GET("/datasets/:id/items", s.handleListDatasetItems)
		api.POST("/datasets/:id/items", s.handleCreateDatasetItem)
		api.PUT("/datasets/:id/items/:itemId", s.handleReviewCase)
		api.DELETE("/datasets/:id/items/:itemId", s.handleDeleteDatasetItem)
		api.POST("/datasets/:id/import", s.handleImportDatasetItems)

		// Evaluators
		api.GET("/evaluators", s.handleListEvaluators)
		api.POST("/evaluators", s.handleCreateEvaluator)
		api.PUT("/evaluators/:id", s.handleUpdateEvaluator)
		api.DELETE("/evaluators/:id", s.handleDeleteEvaluator)
		api.POST("/evaluators/:id/dry-run", s.handleEvaluatorDryRun)
		api.GET("/evaluators/:id/calibration", s.handleEvaluatorCalibration)

		// Agent Targets
		api.GET("/targets", s.handleListTargets)
		api.POST("/targets", s.handleCreateTarget)
		api.PUT("/targets/:id", s.handleUpdateTarget)
		api.DELETE("/targets/:id", s.handleDeleteTarget)

		// Experiments
		api.GET("/experiments", s.handleListExperiments)
		api.POST("/experiments", s.handleCreateExperiment)
		api.GET("/experiments/compare", s.handleCompareExperiments)
		api.GET("/experiments/:id", s.handleGetExperiment)
		api.DELETE("/experiments/:id", s.handleDeleteExperiment)
		api.POST("/experiments/:id/run", s.handleRunExperiment)
		api.GET("/experiments/:id/stream", s.handleStreamExperiment)
		api.GET("/experiments/:id/snapshot", s.handleExperimentSnapshot)
		api.GET("/experiments/:id/runs", s.handleListExperimentRuns)
		api.POST("/experiments/:id/gate-check", s.handleGateCheck)

		// Scores
		api.GET("/scores", s.handleListScores)
		api.POST("/scores", s.handleCreateScore)
		api.GET("/scores/human-export", s.handleExportHumanScores)

		// Annotation Queues & Tasks
		api.GET("/annotation-queues", s.handleListAnnotationQueues)
		api.POST("/annotation-queues", s.handleCreateAnnotationQueue)
		api.GET("/annotation-queues/:id/tasks", s.handleListAnnotationTasks)
		api.POST("/annotation-tasks/:id/submit", s.handleSubmitAnnotationTask)

		// Online Eval Rules
		api.GET("/online-rules", s.handleListOnlineRules)
		api.POST("/online-rules", s.handleCreateOnlineRule)
		api.PUT("/online-rules/:id", s.handleUpdateOnlineRule)
		api.DELETE("/online-rules/:id", s.handleDeleteOnlineRule)

		// Settings
		api.GET("/settings/judge", s.handleGetJudgeSettings)
		api.PUT("/settings/judge", s.handleUpdateJudgeSettings)

		// Analytics
		api.GET("/analytics/overview", s.handleAnalyticsOverview)
		api.GET("/analytics/trends", s.handleAnalyticsTrends)
		api.GET("/analytics/pareto", s.handleAnalyticsPareto)
		api.GET("/analytics/failure-modes", s.handleAnalyticsFailureModes)

		// Agent Asset Hosting: System Prompts, Skills (SKILL.md), MCP Servers & Runtime Bundle
		api.GET("/prompts", s.handleListPrompts)
		api.POST("/prompts", s.handleCreatePrompt)
		api.GET("/prompts/by-slug/:slug", s.handleGetPromptBySlug)
		api.GET("/prompts/:id", s.handleGetPrompt)
		api.DELETE("/prompts/:id", s.handleDeletePrompt)
		api.POST("/prompts/:id/versions", s.handleCreatePromptVersion)
		api.POST("/prompts/:id/activate", s.handleActivatePromptVersion)
		api.POST("/prompts/:id/render", s.handleRenderPrompt)

		api.GET("/skills", s.handleListSkills)
		api.POST("/skills", s.handleCreateSkill)
		api.GET("/skills/by-slug/:slug", s.handleGetSkillBySlug)
		api.GET("/skills/by-slug/:slug/raw", s.handleGetSkillRawMD)
		api.PUT("/skills/:id", s.handleUpdateSkill)
		api.DELETE("/skills/:id", s.handleDeleteSkill)

		api.GET("/mcp-servers", s.handleListMCPServers)
		api.POST("/mcp-servers", s.handleCreateMCPServer)
		api.GET("/mcp-servers/export-config", s.handleExportMCPConfig)
		api.PUT("/mcp-servers/:id", s.handleUpdateMCPServer)
		api.DELETE("/mcp-servers/:id", s.handleDeleteMCPServer)
		api.POST("/mcp-servers/:id/ping", s.handlePingMCPServer)

		api.GET("/registry/bundle", s.handleRegistryBundle)
	}

	// Serve built Vue 3 SPA when STATIC_DIR is configured (production single-port mode)
	if s.staticDir != "" {
		if info, err := os.Stat(s.staticDir); err == nil && info.IsDir() {
			r.NoRoute(func(c *gin.Context) {
				reqPath := c.Request.URL.Path
				if strings.HasPrefix(reqPath, "/api/") || strings.HasPrefix(reqPath, "/v1/") {
					c.JSON(http.StatusNotFound, gin.H{"error": "endpoint not found"})
					return
				}
				cleanPath := filepath.Clean(reqPath)
				fullPath := filepath.Join(s.staticDir, cleanPath)
				if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
					if strings.HasPrefix(reqPath, "/assets/") {
						c.Header("Cache-Control", "public, max-age=31536000, immutable")
					} else if strings.HasSuffix(reqPath, ".html") || reqPath == "/" {
						c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
					}
					c.File(fullPath)
					return
				}
				// Never fall back to index.html for missing JS/CSS/asset chunks so router.onError can auto-recover
				if strings.HasPrefix(reqPath, "/assets/") ||
					strings.HasSuffix(reqPath, ".js") ||
					strings.HasSuffix(reqPath, ".css") ||
					strings.HasSuffix(reqPath, ".map") {
					c.Status(http.StatusNotFound)
					return
				}
				c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
				c.File(filepath.Join(s.staticDir, "index.html"))
			})
		}
	}

	return r
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) projectID(c *gin.Context) string {
	if pid := c.Query("project_id"); pid != "" {
		return pid
	}
	return "proj_default"
}

func (s *Server) handleListProjects(c *gin.Context) {
	list, err := s.repo.ListProjects(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

// --- Ingestion ---

func (s *Server) handleOTLPIngest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<20)
	var req ingestion.OTLPTraceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid OTLP JSON payload: " + err.Error()})
		return
	}
	pid := s.projectID(c)
	traces, obs := ingestion.ParseOTLP(pid, &req)
	obsByTrace := map[string][]domain.Observation{}
	for _, o := range obs {
		obsByTrace[o.TraceID] = append(obsByTrace[o.TraceID], o)
	}
	var onlineScores int
	for i := range traces {
		signature := traceSignature(traces[i], obsByTrace[traces[i].ID])
		if s.isDuplicateTrace(c.Request.Context(), &traces[i], signature) {
			continue
		}
		if err := s.repo.SaveTrace(c.Request.Context(), &traces[i]); err != nil {
			c.JSON(500, gin.H{"error": "trace storage failed"})
			return
		}
		tObs := obsByTrace[traces[i].ID]
		if err := s.repo.SaveObservations(c.Request.Context(), tObs); err != nil {
			c.JSON(500, gin.H{"error": "span storage failed"})
			return
		}
		if traces[i].Metadata == nil {
			traces[i].Metadata = map[string]any{}
		}
		traces[i].Metadata["ingest.signature"] = signature
		if err := s.repo.SaveTrace(c.Request.Context(), &traces[i]); err != nil {
			c.JSON(500, gin.H{"error": "trace completion storage failed"})
			return
		}
		scs := s.expRunner.ApplyOnlineEvalRules(c.Request.Context(), &traces[i], tObs)
		onlineScores += len(scs)
	}
	c.JSON(http.StatusOK, gin.H{
		"status":             "accepted",
		"ingested_traces":    len(traces),
		"ingested_spans":     len(obs),
		"online_eval_scores": onlineScores,
		"partialSuccess":     map[string]any{},
	})
}

func (s *Server) handleBatchIngest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<20)
	var req struct {
		Traces []domain.Trace `json:"traces"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	pid := s.projectID(c)
	now := time.Now().UTC()
	ingestedIDs := []string{}
	for i := range req.Traces {
		tr := &req.Traces[i]
		signature := traceSignature(*tr, tr.Observations)
		if tr.ProjectID == "" {
			tr.ProjectID = pid
		}
		if s.isDuplicateTrace(c.Request.Context(), tr, signature) {
			ingestedIDs = append(ingestedIDs, tr.ID)
			continue
		}
		if tr.ID == "" {
			tr.ID = "tr_" + uuid.NewString()[:10]
		}
		if tr.ProjectID == "" {
			tr.ProjectID = pid
		}
		if tr.Status == "" {
			tr.Status = "OK"
		}
		if tr.StartedAt.IsZero() {
			tr.StartedAt = now
		}
		var totalLat int64
		var inTok, outTok, toolCnt int
		var cost float64
		cur := tr.StartedAt
		for j := range tr.Observations {
			o := &tr.Observations[j]
			if o.ID == "" {
				o.ID = "sp_" + uuid.NewString()[:8]
			}
			o.TraceID = tr.ID
			o.ProjectID = tr.ProjectID
			if o.Status == "" {
				o.Status = "OK"
			}
			if o.StartTime.IsZero() {
				o.StartTime = cur
				o.EndTime = cur.Add(time.Duration(o.LatencyMs) * time.Millisecond)
				cur = o.EndTime
			}
			totalLat += o.LatencyMs
			inTok += o.InputTokens
			outTok += o.OutputTokens
			cost += o.CostUSD
			if o.Type == "TOOL" {
				toolCnt++
			}
		}
		if tr.TotalLatencyMs == 0 {
			tr.TotalLatencyMs = totalLat
		}
		if tr.EndedAt.IsZero() {
			tr.EndedAt = tr.StartedAt.Add(time.Duration(tr.TotalLatencyMs) * time.Millisecond)
		}
		if tr.TotalTokens == 0 {
			tr.InputTokens = inTok
			tr.OutputTokens = outTok
			tr.TotalTokens = inTok + outTok
		}
		if tr.TotalCostUSD == 0 {
			tr.TotalCostUSD = cost
		}
		tr.SpanCount = len(tr.Observations)
		tr.ToolCallCount = toolCnt
		hasLoop, _ := ingestion.DetectLoop(tr.Observations)
		tr.HasLoop = hasLoop

		tr.Input = ingestion.RedactText(tr.Input)
		tr.Output = ingestion.RedactText(tr.Output)
		if tr.Metadata != nil {
			tr.Metadata = ingestion.Redact(tr.Metadata).(map[string]any)
		}
		for j := range tr.Observations {
			o := &tr.Observations[j]
			o.Input = ingestion.RedactText(o.Input)
			o.Output = ingestion.RedactText(o.Output)
			o.StatusMessage = ingestion.RedactText(o.StatusMessage)
			if o.Attributes != nil {
				o.Attributes = ingestion.Redact(o.Attributes).(map[string]any)
			}
		}
		if err := s.repo.SaveTrace(c.Request.Context(), tr); err != nil {
			c.JSON(500, gin.H{"error": "trace storage failed"})
			return
		}
		if err := s.repo.SaveObservations(c.Request.Context(), tr.Observations); err != nil {
			c.JSON(500, gin.H{"error": "span storage failed"})
			return
		}
		if tr.Metadata == nil {
			tr.Metadata = map[string]any{}
		}
		tr.Metadata["ingest.signature"] = signature
		if err := s.repo.SaveTrace(c.Request.Context(), tr); err != nil {
			c.JSON(500, gin.H{"error": "trace completion storage failed"})
			return
		}
		_ = s.expRunner.ApplyOnlineEvalRules(c.Request.Context(), tr, tr.Observations)
		ingestedIDs = append(ingestedIDs, tr.ID)
	}
	c.JSON(http.StatusOK, gin.H{"ingested_count": len(ingestedIDs), "trace_ids": ingestedIDs})
}

// --- Traces ---

func (s *Server) handleListTraces(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	f := domain.TraceFilter{
		ProjectID: s.projectID(c),
		SessionID: c.Query("session_id"), TurnID: c.Query("turn_id"),
		Search:       c.Query("search"),
		Status:       c.Query("status"),
		AgentVersion: c.Query("agent_version"),
		ToolName:     c.Query("tool"),
		Limit:        limit,
		Offset:       offset,
	}
	if hl := c.Query("has_loop"); hl == "true" || hl == "false" {
		b := hl == "true"
		f.HasLoop = &b
	}
	items, total, err := s.repo.ListTraces(c.Request.Context(), f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.Trace{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func (s *Server) handleGetTrace(c *gin.Context) {
	tr, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	if tr.ProjectID != s.projectID(c) {
		c.JSON(404, gin.H{"error": "trace not found"})
		return
	}
	c.JSON(http.StatusOK, ingestion.Redact(tr))
}

func (s *Server) handleGetTraceGraph(c *gin.Context) {
	obs, err := s.repo.ListObservationsByTrace(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace observations not found"})
		return
	}
	graph := ingestion.BuildTraceGraph(c.Param("id"), obs)
	c.JSON(http.StatusOK, graph)
}

func (s *Server) handlePromoteTrace(c *gin.Context) {
	tr, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	var req struct {
		Target         string `json:"target"` // "dataset" | "annotation_queue"
		DatasetID      string `json:"dataset_id"`
		QueueID        string `json:"queue_id"`
		ExpectedOutput string `json:"expected_output"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Target == "annotation_queue" || req.QueueID != "" {
		qid := req.QueueID
		if qid == "" {
			queues, _ := s.repo.ListAnnotationQueues(c.Request.Context(), tr.ProjectID)
			if len(queues) > 0 {
				qid = queues[0].ID
			}
		}
		task := domain.AnnotationTask{
			ID: "at_" + uuid.NewString()[:8], QueueID: qid, TraceID: tr.ID,
			Status: "PENDING", Assignee: "reviewer", CreatedAt: time.Now().UTC(),
		}
		if err := s.repo.CreateAnnotationTask(c.Request.Context(), &task); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"promoted_to": "annotation_queue", "task": task})
		return
	}

	// Default: promote to Dataset
	dsID := req.DatasetID
	if dsID == "" {
		datasets, _ := s.repo.ListDatasets(c.Request.Context(), tr.ProjectID)
		if len(datasets) > 0 {
			dsID = datasets[0].ID
		}
	}
	var tools []string
	for _, o := range tr.Observations {
		if o.Type == "TOOL" {
			tools = append(tools, o.Name)
		}
	}
	review := "pending"
	if strings.TrimSpace(req.ExpectedOutput) != "" {
		review = "approved"
	}
	item := domain.DatasetItem{
		ID:             "item_" + uuid.NewString()[:8],
		DatasetID:      dsID,
		Input:          tr.Input,
		ExpectedOutput: req.ExpectedOutput, Spec: domain.CaseSpec{Review: review},
		ExpectedTrajectory: nil,
		Metadata:           map[string]any{"promoted_from_agent": tr.AgentVersion, "had_loop": tr.HasLoop, "observed_tools": tools},
		SourceTraceID:      tr.ID,
		CreatedAt:          time.Now().UTC(),
	}
	if err := s.repo.CreateDatasetItem(c.Request.Context(), &item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"promoted_to": "dataset", "item": item})
}

func (s *Server) handleEvaluateTrace(c *gin.Context) {
	tr, err := s.repo.GetTrace(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	var req struct {
		Spec               domain.CaseSpec `json:"spec"`
		EvaluatorIDs       []string        `json:"evaluator_ids"`
		ExpectedOutput     string          `json:"expected_output"`
		ExpectedTrajectory []string        `json:"expected_trajectory"`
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
		allEvs, _ := s.repo.ListEvaluators(c.Request.Context(), tr.ProjectID)
		for i := range allEvs {
			if allEvs[i].Enabled {
				evaluators = append(evaluators, &allEvs[i])
			}
		}
	}

	judgeCfg, _ := s.repo.GetJudgeSettings(c.Request.Context())
	created := []domain.Score{}
	for _, ev := range evaluators {
		sc := s.engine.Evaluate(c.Request.Context(), ev, evaluator.EvalInput{
			ProjectID:          tr.ProjectID,
			Trace:              tr,
			Observations:       tr.Observations,
			Input:              tr.Input,
			ActualOutput:       tr.Output,
			ExpectedOutput:     req.ExpectedOutput,
			ExpectedTrajectory: req.ExpectedTrajectory, Spec: req.Spec,
		}, judgeCfg)
		_ = s.repo.SaveScore(c.Request.Context(), &sc)
		created = append(created, sc)
	}
	c.JSON(http.StatusOK, gin.H{
		"trace_id":         tr.ID,
		"evaluated_count":  len(created),
		"judge_configured": judgeCfg != nil && judgeCfg.APIKey != "",
		"scores":           created,
	})
}

func (s *Server) handleExportHumanScores(c *gin.Context) {
	scores, err := s.repo.ListAllScores(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var lines []string
	for _, sc := range scores {
		if sc.Source != "HUMAN" {
			continue
		}
		row := map[string]any{
			"trace_id":   sc.TraceID,
			"metric":     sc.Name,
			"score":      sc.ValueNumeric,
			"passed":     sc.Passed,
			"reasoning":  sc.Reasoning,
			"author":     sc.Author,
			"created_at": sc.CreatedAt,
		}
		if tr, err := s.repo.GetTrace(c.Request.Context(), sc.TraceID); err == nil {
			row["input"] = tr.Input
			row["output"] = tr.Output
			row["agent_version"] = tr.AgentVersion
			var tools []string
			for _, o := range tr.Observations {
				if o.Type == "TOOL" {
					tools = append(tools, o.Name)
				}
			}
			row["tool_calls"] = tools
		}
		b, _ := json.Marshal(row)
		lines = append(lines, string(b))
	}
	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=doraeval-human-annotations.jsonl")
	c.String(http.StatusOK, strings.Join(lines, "\n"))
}

// --- Datasets ---

func (s *Server) handleListDatasets(c *gin.Context) {
	list, err := s.repo.ListDatasets(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.Dataset{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateDataset(c *gin.Context) {
	var ds domain.Dataset
	if err := c.ShouldBindJSON(&ds); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if ds.ID == "" {
		ds.ID = "ds_" + uuid.NewString()[:8]
	}
	ds.ProjectID = s.projectID(c)
	if ds.Version == "" {
		ds.Version = "v1.0"
	}
	now := time.Now().UTC()
	ds.CreatedAt = now
	ds.UpdatedAt = now
	if err := s.repo.CreateDataset(c.Request.Context(), &ds); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, ds)
}

func (s *Server) handleGetDataset(c *gin.Context) {
	ds, err := s.repo.GetDataset(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "dataset not found"})
		return
	}
	items, _ := s.repo.ListDatasetItems(c.Request.Context(), ds.ID)
	c.JSON(http.StatusOK, gin.H{"dataset": ds, "items": items})
}

func (s *Server) handleDeleteDataset(c *gin.Context) {
	if err := s.repo.DeleteDataset(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleListDatasetItems(c *gin.Context) {
	items, err := s.repo.ListDatasetItems(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []domain.DatasetItem{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) handleCreateDatasetItem(c *gin.Context) {
	var item domain.DatasetItem
	if err := c.ShouldBindJSON(&item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := item.Spec.Check(); err != nil || strings.TrimSpace(item.Input) == "" {
		c.JSON(400, gin.H{"error": "无效的测评样本或断言"})
		return
	}
	item.ID = "item_" + uuid.NewString()[:8]
	item.DatasetID = c.Param("id")
	item.CreatedAt = time.Now().UTC()
	if err := s.repo.CreateDatasetItem(c.Request.Context(), &item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (s *Server) handleDeleteDatasetItem(c *gin.Context) {
	if err := s.repo.DeleteDatasetItem(c.Request.Context(), c.Param("itemId")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleImportDatasetItems(c *gin.Context) {
	var req struct {
		JSONL string `json:"jsonl"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	dsID := c.Param("id")
	scanner := bufio.NewScanner(strings.NewReader(req.JSONL))
	imported := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var item domain.DatasetItem
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		if item.Input == "" || item.Spec.Check() != nil {
			continue
		}
		item.ID = "item_" + uuid.NewString()[:8]
		item.DatasetID = dsID
		item.CreatedAt = time.Now().UTC()
		if err := s.repo.CreateDatasetItem(c.Request.Context(), &item); err == nil {
			imported++
		}
	}
	c.JSON(http.StatusOK, gin.H{"imported_count": imported})
}

// --- Evaluators ---

func (s *Server) handleListEvaluators(c *gin.Context) {
	list, err := s.repo.ListEvaluators(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.Evaluator{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateEvaluator(c *gin.Context) {
	var ev domain.Evaluator
	if err := c.ShouldBindJSON(&ev); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if ev.ID == "" {
		ev.ID = "ev_" + uuid.NewString()[:8]
	}
	ev.ProjectID = s.projectID(c)
	if ev.PassThreshold == 0 {
		ev.PassThreshold = 0.75
	}
	ev.Enabled = true
	ev.CreatedAt = time.Now().UTC()
	if err := s.repo.CreateEvaluator(c.Request.Context(), &ev); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, ev)
}

func (s *Server) handleUpdateEvaluator(c *gin.Context) {
	var ev domain.Evaluator
	if err := c.ShouldBindJSON(&ev); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ev.ID = c.Param("id")
	ev.ProjectID = s.projectID(c)
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}
	if err := s.repo.UpdateEvaluator(c.Request.Context(), &ev); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, ev)
}

func (s *Server) handleDeleteEvaluator(c *gin.Context) {
	if err := s.repo.DeleteEvaluator(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleEvaluatorDryRun(c *gin.Context) {
	ev, err := s.repo.GetEvaluator(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evaluator not found"})
		return
	}
	var req struct {
		Input              string               `json:"input"`
		ActualOutput       string               `json:"actual_output"`
		ExpectedOutput     string               `json:"expected_output"`
		ExpectedTrajectory []string             `json:"expected_trajectory"`
		Spec               domain.CaseSpec      `json:"spec"`
		ActualObservations []domain.Observation `json:"observations"`
		TotalTokens        *int                 `json:"total_tokens"`
		Duration           *int64               `json:"duration_ms"`
		PreviewUnchanged   *bool                `json:"preview_unchanged"`
		ActualTools        []string             `json:"actual_tools"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	obs := req.ActualObservations
	for i, tn := range req.ActualTools {
		obs = append(obs, domain.Observation{
			ID: fmt.Sprintf("dry_%d", i), Type: "TOOL", Name: tn, Status: "UNKNOWN",
		})
	}
	if err := req.Spec.Check(); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	tr := domain.Trace{Status: "OK", Metadata: map[string]any{"tools_measured": req.ActualTools != nil || req.ActualObservations != nil}, Observations: obs, Input: req.Input, Output: req.ActualOutput}
	if req.TotalTokens != nil {
		tr.TotalTokens = *req.TotalTokens
		tr.Metadata["tokens_measured"] = true
	}
	if req.Duration != nil {
		tr.TotalLatencyMs = *req.Duration
		tr.Metadata["latency_measured"] = true
	}
	if req.PreviewUnchanged != nil {
		tr.Metadata["preview_unchanged"] = *req.PreviewUnchanged
	}
	judgeCfg, _ := s.repo.GetJudgeSettings(c.Request.Context())
	sc := s.engine.Evaluate(c.Request.Context(), ev, evaluator.EvalInput{
		ProjectID: ev.ProjectID, Trace: &tr,
		Observations:       obs,
		Input:              req.Input,
		ActualOutput:       req.ActualOutput,
		ExpectedOutput:     req.ExpectedOutput,
		ExpectedTrajectory: req.ExpectedTrajectory,
		Source:             "DRY_RUN", Spec: req.Spec,
	}, judgeCfg)
	c.JSON(http.StatusOK, sc)
}

// --- Targets ---

func (s *Server) handleListTargets(c *gin.Context) {
	list, err := s.repo.ListTargets(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.AgentTarget{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateTarget(c *gin.Context) {
	var t domain.AgentTarget
	if err := c.ShouldBindJSON(&t); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if t.ID == "" {
		t.ID = "tgt_" + uuid.NewString()[:8]
	}
	t.ProjectID = s.projectID(c)
	t.CreatedAt = time.Now().UTC()
	if err := s.repo.CreateTarget(c.Request.Context(), &t); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, t)
}

func (s *Server) handleUpdateTarget(c *gin.Context) {
	var t domain.AgentTarget
	if err := c.ShouldBindJSON(&t); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t.ID = c.Param("id")
	t.ProjectID = s.projectID(c)
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	if err := s.repo.UpdateTarget(c.Request.Context(), &t); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, t)
}

func (s *Server) handleDeleteTarget(c *gin.Context) {
	if err := s.repo.DeleteTarget(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// --- Experiments ---

func (s *Server) handleListExperiments(c *gin.Context) {
	list, err := s.repo.ListExperiments(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.Experiment{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateExperiment(c *gin.Context) {
	var req struct {
		Mode          string            `json:"mode"`
		SkillID       string            `json:"skill_id"`
		Policy        domain.EvalPolicy `json:"policy"`
		Name          string            `json:"name"`
		Description   string            `json:"description"`
		DatasetID     string            `json:"dataset_id"`
		TargetID      string            `json:"target_id"`
		EvaluatorIDs  []string          `json:"evaluator_ids"`
		TrialsPerItem int               `json:"trials_per_item"`
		AutoRun       bool              `json:"auto_run"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	trials := req.TrialsPerItem
	if trials <= 0 {
		trials = 1
	}
	if trials > 5 {
		trials = 5
	}
	exp := domain.Experiment{
		ID:          "exp_" + uuid.NewString()[:8],
		ProjectID:   s.projectID(c),
		Name:        req.Name,
		Description: req.Description,
		DatasetID:   req.DatasetID, TargetID: req.TargetID,
		EvaluatorIDs:  req.EvaluatorIDs,
		TrialsPerItem: trials,
		Concurrency:   4,
		Status:        "PENDING",

		CreatedAt: time.Now().UTC(),
	}
	if err := s.expRunner.Freeze(c.Request.Context(), &exp, req.Mode, req.SkillID, req.Policy); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := s.repo.CreateExperiment(c.Request.Context(), &exp); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if req.AutoRun {
		s.expRunner.StartAsync(exp.ID)
	}
	c.JSON(http.StatusCreated, exp)
}

func (s *Server) handleGetExperiment(c *gin.Context) {
	exp, err := s.repo.GetExperiment(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "experiment not found"})
		return
	}
	c.JSON(http.StatusOK, exp)
}

func (s *Server) handleDeleteExperiment(c *gin.Context) {
	if err := s.repo.DeleteExperiment(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleRunExperiment(c *gin.Context) {
	expID := c.Param("id")
	if _, err := s.repo.GetExperiment(c.Request.Context(), expID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "experiment not found"})
		return
	}
	if c.Query("sync") == "true" {
		if err := s.expRunner.RunSync(c.Request.Context(), expID, false); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		exp, _ := s.repo.GetExperiment(c.Request.Context(), expID)
		c.JSON(http.StatusOK, exp)
		return
	}
	s.expRunner.StartAsync(expID)
	c.JSON(http.StatusAccepted, gin.H{"experiment_id": expID, "status": "RUNNING"})
}

func (s *Server) handleStreamExperiment(c *gin.Context) {
	expID := c.Param("id")
	exp, err := s.repo.GetExperiment(c.Request.Context(), expID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "experiment not found"})
		return
	}
	ch, unsub := s.expRunner.Subscribe(expID)
	defer unsub()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	// Send initial snapshot immediately
	initEvt := runner.SSEEvent{
		ExperimentID: exp.ID, Status: exp.Status, CompletedRuns: exp.CompletedRuns, TotalRuns: exp.TotalRuns, Summary: exp.Summary,
	}
	c.SSEvent("progress", initEvt)
	c.Writer.Flush()
	if exp.Status == "COMPLETED" || exp.Status == "FAILED" {
		return
	}

	c.Stream(func(w io.Writer) bool {
		select {
		case evt, ok := <-ch:
			if !ok {
				return false
			}
			c.SSEvent("progress", evt)
			return evt.Status != "COMPLETED" && evt.Status != "FAILED"
		case <-c.Request.Context().Done():
			return false
		case <-time.After(25 * time.Second):
			return false
		}
	})
}

func (s *Server) handleListExperimentRuns(c *gin.Context) {
	runs, err := s.repo.ListExperimentRuns(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if runs == nil {
		runs = []domain.ExperimentRun{}
	}
	c.JSON(http.StatusOK, gin.H{"items": runs})
}

func (s *Server) handleCompareExperiments(c *gin.Context) {
	idsParam := c.Query("ids")
	parts := strings.Split(idsParam, ",")
	if len(parts) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provide ?ids=baseline_id,candidate_id"})
		return
	}
	res, err := s.expRunner.CompareExperiments(c.Request.Context(), strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) handleGateCheck(c *gin.Context) {
	exp, err := s.repo.GetExperiment(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "experiment not found"})
		return
	}
	var req struct {
		Rules []domain.GateRule `json:"rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		c.JSON(400, gin.H{"error": "门禁规则格式无效"})
		return
	}
	if len(req.Rules) == 0 {
		req.Rules = []domain.GateRule{
			{Metric: "pass_at_1", Operator: ">=", Value: 0.80},
			{Metric: "pass_power_k", Operator: ">=", Value: 0.65},
			{Metric: "loop_detection", Operator: ">=", Value: 0.95},
			{Metric: "pii_guard", Operator: ">=", Value: 1.0},
		}
	}
	res := runner.EvaluateGate(exp, req.Rules)
	c.JSON(http.StatusOK, res)
}

// --- Scores & Annotations ---

func (s *Server) handleListScores(c *gin.Context) {
	all, err := s.repo.ListAllScores(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	metricFilter := strings.TrimSpace(c.Query("metric"))
	sourceFilter := strings.TrimSpace(c.Query("source"))
	passedFilter := strings.TrimSpace(c.Query("passed"))
	searchFilter := strings.ToLower(strings.TrimSpace(c.Query("search")))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "150"))
	if limit <= 0 || limit > 500 {
		limit = 150
	}

	traceCache := map[string]*domain.Trace{}
	type scoreLogItem struct {
		domain.Score
		TraceName    string `json:"trace_name"`
		TraceInput   string `json:"trace_input"`
		TraceOutput  string `json:"trace_output"`
		AgentVersion string `json:"agent_version"`
	}
	items := []scoreLogItem{}
	unknownCount, errorCount := 0, 0
	passCount := 0
	failCount := 0
	humanCount := 0

	for _, sc := range all {
		if metricFilter != "" && sc.Name != metricFilter {
			continue
		}
		if sourceFilter != "" && sc.Source != sourceFilter {
			continue
		}
		if passedFilter == "true" && !sc.Passed {
			continue
		}
		if passedFilter == "false" && sc.EffectiveOutcome() != "FAIL" {
			continue
		}

		tr, ok := traceCache[sc.TraceID]
		if !ok && sc.TraceID != "" {
			if fetched, err := s.repo.GetTrace(c.Request.Context(), sc.TraceID); err == nil {
				tr = fetched
			}
			traceCache[sc.TraceID] = tr
		}

		item := scoreLogItem{Score: sc}
		if tr != nil {
			item.TraceName = tr.Name
			item.TraceInput = tr.Input
			item.TraceOutput = tr.Output
			item.AgentVersion = tr.AgentVersion
		}
		if searchFilter != "" {
			haystack := strings.ToLower(sc.TraceID + " " + sc.Name + " " + sc.Reasoning + " " + item.TraceName + " " + item.TraceInput + " " + item.AgentVersion)
			if !strings.Contains(haystack, searchFilter) {
				continue
			}
		}

		switch sc.EffectiveOutcome() {
		case "PASS":
			passCount++
		case "FAIL":
			failCount++
		case "UNKNOWN":
			unknownCount++
		default:
			errorCount++
		}
		if sc.Source == "HUMAN" {
			humanCount++
		}
		if len(items) < limit {
			items = append(items, item)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"total": passCount + failCount + unknownCount + errorCount, "unknown_count": unknownCount, "error_count": errorCount,
		"pass_count":  passCount,
		"fail_count":  failCount,
		"human_count": humanCount,
	})
}

func (s *Server) handleCreateScore(c *gin.Context) {
	var sc domain.Score
	if err := c.ShouldBindJSON(&sc); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if sc.ID == "" {
		sc.ID = "sc_" + uuid.NewString()[:10]
	}
	sc.ProjectID = s.projectID(c)
	if sc.DataType == "" {
		sc.DataType = "NUMERIC"
	}
	if sc.Source == "" {
		sc.Source = "HUMAN"
	}
	if sc.Source == "HUMAN" {
		s.bindHumanScore(c.Request.Context(), &sc)
	}
	sc.CreatedAt = time.Now().UTC()
	if err := s.repo.SaveScore(c.Request.Context(), &sc); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, sc)
}

func (s *Server) handleListAnnotationQueues(c *gin.Context) {
	list, err := s.repo.ListAnnotationQueues(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.AnnotationQueue{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateAnnotationQueue(c *gin.Context) {
	var q domain.AnnotationQueue
	if err := c.ShouldBindJSON(&q); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if q.ID == "" {
		q.ID = "aq_" + uuid.NewString()[:8]
	}
	q.ProjectID = s.projectID(c)
	if len(q.RubricMetrics) == 0 {
		q.RubricMetrics = []string{"task_completion", "faithfulness", "policy_compliance"}
	}
	q.CreatedAt = time.Now().UTC()
	if err := s.repo.CreateAnnotationQueue(c.Request.Context(), &q); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, q)
}

func (s *Server) handleListAnnotationTasks(c *gin.Context) {
	tasks, err := s.repo.ListAnnotationTasks(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range tasks {
		if tr, err := s.repo.GetTrace(c.Request.Context(), tasks[i].TraceID); err == nil {
			tasks[i].Trace = tr
		}
	}
	if tasks == nil {
		tasks = []domain.AnnotationTask{}
	}
	c.JSON(http.StatusOK, gin.H{"items": tasks})
}

func (s *Server) handleSubmitAnnotationTask(c *gin.Context) {
	task, err := s.repo.GetAnnotationTask(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "annotation task not found"})
		return
	}
	var req struct {
		Status           string             `json:"status"` // COMPLETED | SKIPPED
		RubricScores     map[string]float64 `json:"rubric_scores"`
		Passed           bool               `json:"passed"`
		CorrectedOutput  string             `json:"corrected_output"`
		Notes            string             `json:"notes"`
		PromoteDatasetID string             `json:"promote_dataset_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	now := time.Now().UTC()
	if req.Status == "" {
		req.Status = "COMPLETED"
	}
	task.Status = req.Status
	task.RubricScores = req.RubricScores
	task.Passed = req.Passed
	task.CorrectedOutput = req.CorrectedOutput
	task.Notes = req.Notes
	task.PromotedDatasetID = req.PromoteDatasetID
	task.CompletedAt = &now
	if err := s.repo.UpdateAnnotationTask(c.Request.Context(), task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if task.Status == "COMPLETED" {
		pid := s.projectID(c)
		for metricKey, val := range req.RubricScores {
			sc := domain.Score{
				ID:           "sc_h_" + uuid.NewString()[:8],
				ProjectID:    pid,
				TraceID:      task.TraceID,
				Name:         metricKey,
				DataType:     "NUMERIC",
				ValueNumeric: val,
				Passed:       val >= 0.7,
				Reasoning:    req.Notes,
				Source:       "HUMAN",
				Author:       "human_reviewer",
				CreatedAt:    now,
			}
			s.bindHumanScore(c.Request.Context(), &sc)
			_ = s.repo.SaveScore(c.Request.Context(), &sc)
		}
		if req.PromoteDatasetID != "" {
			if tr, err := s.repo.GetTrace(c.Request.Context(), task.TraceID); err == nil {
				var tools []string
				for _, o := range tr.Observations {
					if o.Type == "TOOL" {
						tools = append(tools, o.Name)
					}
				}
				expOut := req.CorrectedOutput
				review := "pending"
				if expOut != "" || req.Passed {
					review = "approved"
					if expOut == "" {
						expOut = tr.Output
					}
				}
				if review == "pending" {
					tools = nil
				}
				_ = s.repo.CreateDatasetItem(c.Request.Context(), &domain.DatasetItem{
					ID:             "item_" + uuid.NewString()[:8],
					DatasetID:      req.PromoteDatasetID,
					Input:          tr.Input,
					ExpectedOutput: expOut, Spec: domain.CaseSpec{Review: review},
					ExpectedTrajectory: tools,
					Metadata:           map[string]any{"source": "annotation_queue", "notes": req.Notes},
					SourceTraceID:      tr.ID,
					CreatedAt:          now,
				})
			}
		}
	}
	c.JSON(http.StatusOK, task)
}

// --- Online Eval Rules ---

func (s *Server) handleListOnlineRules(c *gin.Context) {
	list, err := s.repo.ListOnlineRules(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.OnlineEvalRule{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateOnlineRule(c *gin.Context) {
	var r domain.OnlineEvalRule
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if r.ID == "" {
		r.ID = "rule_" + uuid.NewString()[:8]
	}
	r.ProjectID = s.projectID(c)
	if r.SampleRate <= 0 {
		r.SampleRate = 1.0
	}
	if r.AlertThreshold == 0 {
		r.AlertThreshold = 0.75
	}
	r.CreatedAt = time.Now().UTC()
	if err := s.repo.CreateOnlineRule(c.Request.Context(), &r); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, r)
}

func (s *Server) handleUpdateOnlineRule(c *gin.Context) {
	var r domain.OnlineEvalRule
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	r.ID = c.Param("id")
	r.ProjectID = s.projectID(c)
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	if err := s.repo.UpdateOnlineRule(c.Request.Context(), &r); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, r)
}

func (s *Server) handleDeleteOnlineRule(c *gin.Context) {
	if err := s.repo.DeleteOnlineRule(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// --- Judge Settings ---

func (s *Server) handleGetJudgeSettings(c *gin.Context) {
	st, err := s.repo.GetJudgeSettings(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// Never return raw API key back in plain text
	masked := *st
	masked.APIKey = ""
	c.JSON(http.StatusOK, masked)
}

func (s *Server) handleUpdateJudgeSettings(c *gin.Context) {
	existing, _ := s.repo.GetJudgeSettings(c.Request.Context())
	var req domain.JudgeSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.APIKey == "" && existing != nil && req.HasAPIKey {
		req.APIKey = existing.APIKey
	}
	if err := s.repo.SaveJudgeSettings(c.Request.Context(), &req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	req.APIKey = ""
	c.JSON(http.StatusOK, req)
}
