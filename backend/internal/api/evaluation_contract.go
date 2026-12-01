package api

import (
	"agenteval-platform/internal/domain"
	"context"
	"github.com/gin-gonic/gin"
	"strings"
)

// Bind a human label to an identified rubric. Ambiguous labels remain usable
// for review but are not counted as calibration evidence for a specific judge.
func (s *Server) bindHumanScore(ctx context.Context, score *domain.Score) {
	items, err := s.repo.ListEvaluators(ctx, score.ProjectID)
	if err != nil {
		return
	}
	var selected *domain.Evaluator
	for i := range items {
		if items[i].MetricKey != score.Name || score.EvaluatorID != "" && items[i].ID != score.EvaluatorID {
			continue
		}
		if selected != nil {
			return
		}
		selected = &items[i]
	}
	if selected == nil {
		return
	}
	cfg, err := s.repo.GetJudgeSettings(ctx)
	if err != nil {
		return
	}
	score.EvaluatorID = selected.ID
	score.EvaluatorVersion = domain.EvalVersion(selected, cfg)
}
func (s *Server) handleReviewCase(c *gin.Context) {
	ctx := c.Request.Context()
	ds, err := s.repo.GetDataset(ctx, c.Param("id"))
	if err != nil || ds.ProjectID != s.projectID(c) {
		c.JSON(404, gin.H{"error": "数据集不存在"})
		return
	}
	items, err := s.repo.ListDatasetItems(ctx, ds.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "样本不可用"})
		return
	}
	for _, old := range items {
		if old.ID != c.Param("itemId") {
			continue
		}
		var item domain.DatasetItem
		if c.ShouldBindJSON(&item) != nil || strings.TrimSpace(item.Input) == "" || item.Spec.Check() != nil {
			c.JSON(400, gin.H{"error": "样本输入或断言无效"})
			return
		}
		item.ID, item.DatasetID, item.CreatedAt, item.SourceTraceID = old.ID, old.DatasetID, old.CreatedAt, old.SourceTraceID
		if item.Metadata == nil {
			item.Metadata = old.Metadata
		}
		if old.Spec.Review == "pending" && item.Spec.Review != "approved" {
			item.Spec.Review = "pending"
		}
		if err = s.repo.CreateDatasetItem(ctx, &item); err != nil {
			c.JSON(500, gin.H{"error": "样本保存失败"})
			return
		}
		c.JSON(200, item)
		return
	}
	c.JSON(404, gin.H{"error": "样本不存在"})
}
func (s *Server) handleExperimentSnapshot(c *gin.Context) {
	exp, err := s.repo.GetExperiment(c.Request.Context(), c.Param("id"))
	if err != nil || exp.ProjectID != s.projectID(c) {
		c.JSON(404, gin.H{"error": "实验不存在"})
		return
	}
	if exp.Snapshot == nil {
		c.JSON(404, gin.H{"error": "该历史实验未保存快照"})
		return
	}
	snap := *exp.Snapshot
	snap.Recordings = nil
	c.JSON(200, snap)
}
