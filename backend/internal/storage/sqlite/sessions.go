package sqlite

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"agenteval-platform/internal/domain"
)

func buildSessionSummary(sessionID, projectID string, turns []domain.Trace) domain.SessionSummary {
	s := domain.SessionSummary{
		SessionID: sessionID,
		ProjectID: projectID,
		Status:    "OK",
		TurnCount: len(turns),
		TraceIDs:  make([]string, 0, len(turns)),
	}
	if len(turns) == 0 {
		return s
	}
	s.StartedAt = turns[0].StartedAt
	s.EndedAt = turns[0].EndedAt
	var taskScoreSum float64
	var taskScoreCnt int

	for i, tr := range turns {
		s.TraceIDs = append(s.TraceIDs, tr.ID)
		if s.UserID == "" && tr.UserID != "" {
			s.UserID = tr.UserID
		}
		if tr.AgentVersion != "" {
			s.AgentVersion = tr.AgentVersion
		}
		if i == 0 {
			s.FirstInput = tr.Input
			if s.FirstInput == "" {
				s.FirstInput = tr.Name
			}
		}
		s.LastInput = tr.Input
		if s.LastInput == "" {
			s.LastInput = tr.Name
		}
		s.LastOutput = tr.Output
		if tr.Status == "ERROR" {
			s.ErrorCount++
			s.Status = "ERROR"
		}
		if tr.HasLoop {
			s.LoopCount++
		}
		s.TotalLatencyMs += tr.TotalLatencyMs
		s.InputTokens += tr.InputTokens
		s.OutputTokens += tr.OutputTokens
		s.TotalTokens += tr.TotalTokens
		s.TotalCostUSD += tr.TotalCostUSD
		s.SpanCount += tr.SpanCount
		s.ToolCallCount += tr.ToolCallCount
		if tr.StartedAt.Before(s.StartedAt) {
			s.StartedAt = tr.StartedAt
		}
		if tr.EndedAt.After(s.EndedAt) {
			s.EndedAt = tr.EndedAt
		}
		for _, sc := range tr.Scores {
			if sc.Name == "task_completion" && sc.Source != "HUMAN" && sc.Valid() {
				taskScoreSum += sc.ValueNumeric
				taskScoreCnt++
				break
			}
		}
	}
	if s.TurnCount > 0 {
		s.AvgLatencyMs = s.TotalLatencyMs / int64(s.TurnCount)
	}
	if !s.EndedAt.Before(s.StartedAt) {
		s.DurationMs = s.EndedAt.Sub(s.StartedAt).Milliseconds()
	}
	if taskScoreCnt > 0 {
		avg := taskScoreSum / float64(taskScoreCnt)
		s.AvgTaskScore = &avg
	}
	return s
}

func (s *Store) ListSessions(ctx context.Context, f domain.SessionFilter) ([]domain.SessionSummary, int, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, session_id, user_id, name, status, input, output,
	metadata_json, tags_json, total_latency_ms, ttft_ms,
	input_tokens, output_tokens, total_tokens, total_cost_usd,
	span_count, tool_call_count, has_loop, agent_version, release,
	started_at, ended_at
FROM traces
WHERE project_id = ? AND TRIM(session_id) != ''
ORDER BY started_at ASC`, f.ProjectID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	grouped := map[string][]domain.Trace{}
	order := []string{}
	for rows.Next() {
		tr, err := scanTrace(rows)
		if err != nil {
			return nil, 0, err
		}
		sid := strings.TrimSpace(tr.SessionID)
		if _, exists := grouped[sid]; !exists {
			order = append(order, sid)
		}
		grouped[sid] = append(grouped[sid], tr)
	}

	// Preload non-human task_completion scores for project to populate AvgTaskScore
	scoreRows, err := s.db.QueryContext(ctx, `
SELECT trace_id, value_numeric, passed, value_string, outcome
FROM scores
WHERE project_id = ? AND name = 'task_completion' AND source != 'HUMAN'
ORDER BY created_at DESC`, f.ProjectID)
	traceTaskScore := map[string]domain.Score{}
	if err == nil {
		defer scoreRows.Close()
		for scoreRows.Next() {
			var tid, vs, outcome string
			var val float64
			var passed int
			if scoreRows.Scan(&tid, &val, &passed, &vs, &outcome) == nil {
				if _, seen := traceTaskScore[tid]; !seen {
					traceTaskScore[tid] = domain.Score{
						TraceID:      tid,
						Name:         "task_completion",
						ValueNumeric: val,
						Passed:       passed == 1,
						ValueString:  vs,
						Outcome:      outcome,
						Source:       "AUTO",
					}
				}
			}
		}
	}

	searchLow := strings.ToLower(strings.TrimSpace(f.Search))
	statusUp := strings.ToUpper(strings.TrimSpace(f.Status))
	agentVer := strings.TrimSpace(f.AgentVersion)

	matched := make([]domain.SessionSummary, 0, len(order))
	for _, sid := range order {
		turns := grouped[sid]
		for i := range turns {
			if sc, ok := traceTaskScore[turns[i].ID]; ok {
				turns[i].Scores = []domain.Score{sc}
			}
		}
		sum := buildSessionSummary(sid, f.ProjectID, turns)

		if f.MinTurns > 0 && sum.TurnCount < f.MinTurns {
			continue
		}
		if statusUp == "ERROR" && sum.ErrorCount == 0 {
			continue
		}
		if statusUp == "OK" && sum.ErrorCount > 0 {
			continue
		}
		if f.HasLoop != nil {
			if *f.HasLoop && sum.LoopCount == 0 {
				continue
			}
			if !*f.HasLoop && sum.LoopCount > 0 {
				continue
			}
		}
		if agentVer != "" && sum.AgentVersion != agentVer {
			continue
		}
		if searchLow != "" {
			hit := strings.Contains(strings.ToLower(sum.SessionID), searchLow) ||
				strings.Contains(strings.ToLower(sum.AgentVersion), searchLow)
			if !hit {
				for _, tr := range turns {
					if strings.Contains(strings.ToLower(tr.ID+" "+tr.Name+" "+tr.Input+" "+tr.Output), searchLow) {
						hit = true
						break
					}
				}
			}
			if !hit {
				continue
			}
		}
		matched = append(matched, sum)
	}

	sort.Slice(matched, func(i, j int) bool {
		if !matched[i].EndedAt.Equal(matched[j].EndedAt) {
			return matched[i].EndedAt.After(matched[j].EndedAt)
		}
		return matched[i].StartedAt.After(matched[j].StartedAt)
	})

	total := len(matched)
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []domain.SessionSummary{}, total, nil
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

func (s *Store) GetSession(ctx context.Context, projectID, sessionID string) (*domain.SessionDetail, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, session_id, user_id, name, status, input, output,
	metadata_json, tags_json, total_latency_ms, ttft_ms,
	input_tokens, output_tokens, total_tokens, total_cost_usd,
	span_count, tool_call_count, has_loop, agent_version, release,
	started_at, ended_at
FROM traces
WHERE project_id = ? AND session_id = ?
ORDER BY started_at ASC`, projectID, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	turns := []domain.Trace{}
	for rows.Next() {
		tr, err := scanTrace(rows)
		if err != nil {
			return nil, err
		}
		turns = append(turns, tr)
	}
	if len(turns) == 0 {
		return nil, sql.ErrNoRows
	}

	toolUsage := map[string]int{}
	diagCount := 0
	for i := range turns {
		obs, err := s.ListObservationsByTrace(ctx, turns[i].ID)
		if err == nil {
			turns[i].Observations = obs
			for _, o := range obs {
				if o.Type == "TOOL" && o.Name != "" {
					toolUsage[o.Name]++
				}
			}
		}
		scores, err := s.ListScoresByTrace(ctx, turns[i].ID)
		if err == nil {
			turns[i].Scores = scores
		}
		diags, err := s.ListTraceDiagnosesByTrace(ctx, turns[i].ID)
		if err == nil {
			diagCount += len(diags)
		}
	}

	summary := buildSessionSummary(sessionID, projectID, turns)
	return &domain.SessionDetail{
		Summary:        summary,
		Turns:          turns,
		ToolUsage:      toolUsage,
		DiagnosisCount: diagCount,
	}, nil
}
