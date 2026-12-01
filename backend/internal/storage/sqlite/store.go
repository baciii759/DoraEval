package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/ingestion"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func NewStore(dbPath string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	ddl := `
CREATE TABLE IF NOT EXISTS projects (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT DEFAULT '',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS traces (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	session_id TEXT DEFAULT '',
	user_id TEXT DEFAULT '',
	name TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'OK',
	input TEXT DEFAULT '',
	output TEXT DEFAULT '',
	metadata_json TEXT DEFAULT '{}',
	tags_json TEXT DEFAULT '[]',
	total_latency_ms INTEGER DEFAULT 0,
	ttft_ms INTEGER DEFAULT 0,
	input_tokens INTEGER DEFAULT 0,
	output_tokens INTEGER DEFAULT 0,
	total_tokens INTEGER DEFAULT 0,
	total_cost_usd REAL DEFAULT 0,
	span_count INTEGER DEFAULT 0,
	tool_call_count INTEGER DEFAULT 0,
	has_loop INTEGER DEFAULT 0,
	agent_version TEXT DEFAULT '',
	release TEXT DEFAULT '',
	started_at DATETIME NOT NULL,
	ended_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_traces_proj_time ON traces(project_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_traces_turn ON traces(project_id,json_extract(metadata_json, '$."folio.turn_id"'));
CREATE INDEX IF NOT EXISTS idx_traces_session ON traces(project_id,session_id,started_at DESC);

CREATE TABLE IF NOT EXISTS observations (
	id TEXT PRIMARY KEY,
	trace_id TEXT NOT NULL,
	parent_observation_id TEXT DEFAULT '',
	project_id TEXT NOT NULL,
	type TEXT NOT NULL,
	name TEXT NOT NULL,
	model TEXT DEFAULT '',
	provider TEXT DEFAULT '',
	input TEXT DEFAULT '',
	output TEXT DEFAULT '',
	attributes_json TEXT DEFAULT '{}',
	status TEXT NOT NULL DEFAULT 'OK',
	status_message TEXT DEFAULT '',
	start_time DATETIME NOT NULL,
	end_time DATETIME NOT NULL,
	latency_ms INTEGER DEFAULT 0,
	ttft_ms INTEGER DEFAULT 0,
	input_tokens INTEGER DEFAULT 0,
	output_tokens INTEGER DEFAULT 0,
	cached_tokens INTEGER DEFAULT 0,
	reasoning_tokens INTEGER DEFAULT 0,
	cost_usd REAL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_obs_trace ON observations(trace_id, start_time ASC);

CREATE TABLE IF NOT EXISTS scores (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	trace_id TEXT NOT NULL,
	observation_id TEXT DEFAULT '',
	experiment_id TEXT DEFAULT '',
	experiment_run_id TEXT DEFAULT '',
	evaluator_id TEXT DEFAULT '',
	name TEXT NOT NULL,
	data_type TEXT NOT NULL DEFAULT 'NUMERIC',
	value_numeric REAL DEFAULT 0,
	value_string TEXT DEFAULT '',
	passed INTEGER DEFAULT 0,
	reasoning TEXT DEFAULT '',
	source TEXT NOT NULL DEFAULT 'AUTO_RULE',
	author TEXT DEFAULT '',
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_scores_trace ON scores(trace_id);
CREATE INDEX IF NOT EXISTS idx_scores_exp ON scores(experiment_id);

CREATE TABLE IF NOT EXISTS datasets (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	description TEXT DEFAULT '',
	version TEXT DEFAULT 'v1.0',
	tags_json TEXT DEFAULT '[]',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS dataset_items (
	id TEXT PRIMARY KEY,
	dataset_id TEXT NOT NULL,
	input TEXT NOT NULL,
	expected_output TEXT DEFAULT '',
	expected_trajectory_json TEXT DEFAULT '[]',
	metadata_json TEXT DEFAULT '{}',
	source_trace_id TEXT DEFAULT '',
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ds_items ON dataset_items(dataset_id);

CREATE TABLE IF NOT EXISTS evaluators (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	metric_key TEXT NOT NULL,
	category TEXT NOT NULL,
	type TEXT NOT NULL,
	description TEXT DEFAULT '',
	config_json TEXT DEFAULT '{}',
	pass_threshold REAL DEFAULT 0.7,
	enabled INTEGER DEFAULT 1,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_targets (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	type TEXT NOT NULL,
	endpoint_url TEXT DEFAULT '',
	model TEXT DEFAULT '',
	prompt_version TEXT DEFAULT 'v1.0',
	system_prompt TEXT DEFAULT '',
	config_json TEXT DEFAULT '{}',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS experiments (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	description TEXT DEFAULT '',
	dataset_id TEXT NOT NULL,
	dataset_name TEXT DEFAULT '',
	target_id TEXT NOT NULL,
	target_name TEXT DEFAULT '',
	prompt_version TEXT DEFAULT '',
	evaluator_ids_json TEXT DEFAULT '[]',
	trials_per_item INTEGER DEFAULT 1,
	concurrency INTEGER DEFAULT 4,
	status TEXT NOT NULL DEFAULT 'PENDING',
	total_runs INTEGER DEFAULT 0,
	completed_runs INTEGER DEFAULT 0,
	summary_json TEXT DEFAULT '{}',
	created_at DATETIME NOT NULL,
	completed_at DATETIME
);

CREATE TABLE IF NOT EXISTS experiment_runs (
	id TEXT PRIMARY KEY,
	experiment_id TEXT NOT NULL,
	dataset_item_id TEXT NOT NULL,
	trial_index INTEGER DEFAULT 1,
	trace_id TEXT DEFAULT '',
	input TEXT DEFAULT '',
	expected_output TEXT DEFAULT '',
	actual_output TEXT DEFAULT '',
	status TEXT NOT NULL DEFAULT 'OK',
	passed INTEGER DEFAULT 0,
	latency_ms INTEGER DEFAULT 0,
	cost_usd REAL DEFAULT 0,
	tokens INTEGER DEFAULT 0,
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_exp_runs ON experiment_runs(experiment_id);

CREATE TABLE IF NOT EXISTS annotation_queues (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	description TEXT DEFAULT '',
	rubric_metrics_json TEXT DEFAULT '[]',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS annotation_tasks (
	id TEXT PRIMARY KEY,
	queue_id TEXT NOT NULL,
	trace_id TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'PENDING',
	assignee TEXT DEFAULT 'reviewer',
	rubric_scores_json TEXT DEFAULT '{}',
	passed INTEGER DEFAULT 0,
	corrected_output TEXT DEFAULT '',
	notes TEXT DEFAULT '',
	promoted_dataset_id TEXT DEFAULT '',
	created_at DATETIME NOT NULL,
	completed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_annot_queue ON annotation_tasks(queue_id);

CREATE TABLE IF NOT EXISTS online_eval_rules (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	enabled INTEGER DEFAULT 1,
	sample_rate REAL DEFAULT 1.0,
	filter_agent_version TEXT DEFAULT '',
	filter_status TEXT DEFAULT '',
	evaluator_ids_json TEXT DEFAULT '[]',
	alert_threshold REAL DEFAULT 0.7,
	hit_count INTEGER DEFAULT 0,
	alert_count INTEGER DEFAULT 0,
	last_triggered_at DATETIME,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS kv_settings (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS prompts (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	slug TEXT NOT NULL,
	description TEXT DEFAULT '',
	tags_json TEXT DEFAULT '[]',
	active_version INTEGER DEFAULT 1,
	latest_version INTEGER DEFAULT 1,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	UNIQUE(project_id, slug)
);

CREATE TABLE IF NOT EXISTS prompt_versions (
	id TEXT PRIMARY KEY,
	prompt_id TEXT NOT NULL,
	version INTEGER NOT NULL,
	content TEXT NOT NULL,
	variables_json TEXT DEFAULT '[]',
	model_hint TEXT DEFAULT '',
	commit_message TEXT DEFAULT '',
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_prompt_versions ON prompt_versions(prompt_id, version DESC);

CREATE TABLE IF NOT EXISTS skills (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	slug TEXT NOT NULL,
	version TEXT DEFAULT '1.0.0',
	description TEXT DEFAULT '',
	category TEXT DEFAULT 'general',
	tags_json TEXT DEFAULT '[]',
	skill_md TEXT NOT NULL,
	resources_json TEXT DEFAULT '{}',
	required_tools_json TEXT DEFAULT '[]',
	enabled INTEGER DEFAULT 1,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	UNIQUE(project_id, slug)
);

CREATE TABLE IF NOT EXISTS mcp_servers (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	name TEXT NOT NULL,
	slug TEXT NOT NULL,
	description TEXT DEFAULT '',
	version TEXT DEFAULT '1.0.0',
	transport TEXT NOT NULL DEFAULT 'streamable_http',
	endpoint_url TEXT DEFAULT '',
	command TEXT DEFAULT '',
	args_json TEXT DEFAULT '[]',
	headers_json TEXT DEFAULT '{}',
	env_json TEXT DEFAULT '{}',
	tools_json TEXT DEFAULT '[]',
	enabled INTEGER DEFAULT 1,
	health_status TEXT DEFAULT 'UNKNOWN',
	last_error TEXT DEFAULT '',
	last_checked_at DATETIME,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	UNIQUE(project_id, slug)
);

CREATE TABLE IF NOT EXISTS trace_diagnoses (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	trace_id TEXT NOT NULL,
	severity TEXT NOT NULL DEFAULT 'HIGH',
	category TEXT NOT NULL DEFAULT 'UNKNOWN',
	category_label TEXT DEFAULT '',
	summary TEXT DEFAULT '',
	root_cause TEXT DEFAULT '',
	error_chain_json TEXT DEFAULT '[]',
	evidence_json TEXT DEFAULT '[]',
	suggestions_json TEXT DEFAULT '[]',
	log_digest TEXT DEFAULT '',
	analysis_source TEXT NOT NULL DEFAULT 'RULE_ENGINE',
	model TEXT DEFAULT '',
	status TEXT NOT NULL DEFAULT 'OPEN',
	note TEXT DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_diag_trace ON trace_diagnoses(trace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_diag_proj ON trace_diagnoses(project_id, created_at DESC);
`
	if _, err := s.db.Exec(ddl); err != nil {
		return err
	}
	return s.migrateEvaluationColumns()
}

func marshalJSON(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Projects ---

func (s *Store) EnsureDefaultProject(ctx context.Context) (*domain.Project, error) {
	projects, err := s.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	if len(projects) > 0 {
		return &projects[0], nil
	}
	p := &domain.Project{
		ID:          "proj_default",
		Name:        "DoraEval Studio (Default)",
		Description: "AI Agent 评测、Trace 可观测与回归测试默认项目",
		CreatedAt:   time.Now().UTC(),
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO projects (id, name, description, created_at) VALUES (?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]domain.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, description, created_at FROM projects ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Project
	for rows.Next() {
		var p domain.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.CreatedAt); err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, nil
}

// --- Traces & Observations ---

func (s *Store) SaveTrace(ctx context.Context, t *domain.Trace) error {
	t.Input = ingestion.RedactText(t.Input)
	t.Output = ingestion.RedactText(t.Output)
	if t.Metadata != nil {
		t.Metadata = ingestion.Redact(t.Metadata).(map[string]any)
	}
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO traces (
	id, project_id, session_id, user_id, name, status, input, output,
	metadata_json, tags_json, total_latency_ms, ttft_ms,
	input_tokens, output_tokens, total_tokens, total_cost_usd,
	span_count, tool_call_count, has_loop, agent_version, release,
	started_at, ended_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.SessionID, t.UserID, t.Name, t.Status, t.Input, t.Output,
		marshalJSON(t.Metadata, "{}"), marshalJSON(t.Tags, "[]"),
		t.TotalLatencyMs, t.TTFTMs, t.InputTokens, t.OutputTokens, t.TotalTokens, t.TotalCostUSD,
		t.SpanCount, t.ToolCallCount, boolToInt(t.HasLoop), t.AgentVersion, t.Release,
		t.StartedAt, t.EndedAt,
	)
	return err
}

func (s *Store) SaveObservations(ctx context.Context, obs []domain.Observation) error {
	if len(obs) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `
INSERT OR REPLACE INTO observations (
	id, trace_id, parent_observation_id, project_id, type, name, model, provider,
	input, output, attributes_json, status, status_message,
	start_time, end_time, latency_ms, ttft_ms,
	input_tokens, output_tokens, cached_tokens, reasoning_tokens, cost_usd
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, o := range obs {
		o.Input = ingestion.RedactText(o.Input)
		o.Output = ingestion.RedactText(o.Output)
		o.StatusMessage = ingestion.RedactText(o.StatusMessage)
		if o.Attributes != nil {
			o.Attributes = ingestion.Redact(o.Attributes).(map[string]any)
		}
		_, err := stmt.ExecContext(ctx,
			o.ID, o.TraceID, o.ParentObservationID, o.ProjectID, o.Type, o.Name, o.Model, o.Provider,
			o.Input, o.Output, marshalJSON(o.Attributes, "{}"), o.Status, o.StatusMessage,
			o.StartTime, o.EndTime, o.LatencyMs, o.TTFTMs,
			o.InputTokens, o.OutputTokens, o.CachedTokens, o.ReasoningTokens, o.CostUSD,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListTraces(ctx context.Context, f domain.TraceFilter) ([]domain.Trace, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.ProjectID != "" {
		where = append(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}

	if f.SessionID != "" {
		where = append(where, "session_id = ?")
		args = append(args, f.SessionID)
	}
	if f.TurnID != "" {
		where = append(where, `json_extract(metadata_json, '$."folio.turn_id"') = ?`)
		args = append(args, f.TurnID)
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.AgentVersion != "" {
		where = append(where, "agent_version = ?")
		args = append(args, f.AgentVersion)
	}
	if f.HasLoop != nil {
		where = append(where, "has_loop = ?")
		args = append(args, boolToInt(*f.HasLoop))
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		where = append(where, "(name LIKE ? OR input LIKE ? OR output LIKE ? OR id LIKE ? OR session_id LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if f.ToolName != "" {
		where = append(where, "EXISTS (SELECT 1 FROM observations o WHERE o.trace_id = traces.id AND o.type = 'TOOL' AND o.name LIKE ?)")
		args = append(args, "%"+f.ToolName+"%")
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM traces WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	q := fmt.Sprintf(`
SELECT id, project_id, session_id, user_id, name, status, input, output,
	metadata_json, tags_json, total_latency_ms, ttft_ms,
	input_tokens, output_tokens, total_tokens, total_cost_usd,
	span_count, tool_call_count, has_loop, agent_version, release,
	started_at, ended_at
FROM traces WHERE %s ORDER BY started_at DESC LIMIT ? OFFSET ?`, whereSQL)
	args = append(args, limit, f.Offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var traces []domain.Trace
	for rows.Next() {
		t, err := scanTrace(rows)
		if err != nil {
			return nil, 0, err
		}
		traces = append(traces, t)
	}
	for i := range traces {
		scores, _ := s.ListScoresByTrace(ctx, traces[i].ID)
		traces[i].Scores = scores
	}
	return traces, total, nil
}

func scanTrace(scanner interface{ Scan(...any) error }) (domain.Trace, error) {
	var t domain.Trace
	var metaJSON, tagsJSON string
	var hasLoop int
	err := scanner.Scan(
		&t.ID, &t.ProjectID, &t.SessionID, &t.UserID, &t.Name, &t.Status, &t.Input, &t.Output,
		&metaJSON, &tagsJSON, &t.TotalLatencyMs, &t.TTFTMs,
		&t.InputTokens, &t.OutputTokens, &t.TotalTokens, &t.TotalCostUSD,
		&t.SpanCount, &t.ToolCallCount, &hasLoop, &t.AgentVersion, &t.Release,
		&t.StartedAt, &t.EndedAt,
	)
	if err != nil {
		return t, err
	}
	t.HasLoop = hasLoop == 1
	_ = json.Unmarshal([]byte(metaJSON), &t.Metadata)
	_ = json.Unmarshal([]byte(tagsJSON), &t.Tags)
	if t.Metadata == nil {
		t.Metadata = map[string]any{}
	}
	if t.Tags == nil {
		t.Tags = []string{}
	}
	return t, nil
}

func (s *Store) GetTrace(ctx context.Context, id string) (*domain.Trace, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, session_id, user_id, name, status, input, output,
	metadata_json, tags_json, total_latency_ms, ttft_ms,
	input_tokens, output_tokens, total_tokens, total_cost_usd,
	span_count, tool_call_count, has_loop, agent_version, release,
	started_at, ended_at
FROM traces WHERE id = ?`, id)
	t, err := scanTrace(row)
	if err != nil {
		return nil, err
	}
	obs, err := s.ListObservationsByTrace(ctx, id)
	if err == nil {
		t.Observations = obs
	}
	scores, err := s.ListScoresByTrace(ctx, id)
	if err == nil {
		t.Scores = scores
	}
	return &t, nil
}

func (s *Store) ListObservationsByTrace(ctx context.Context, traceID string) ([]domain.Observation, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, trace_id, parent_observation_id, project_id, type, name, model, provider,
	input, output, attributes_json, status, status_message,
	start_time, end_time, latency_ms, ttft_ms,
	input_tokens, output_tokens, cached_tokens, reasoning_tokens, cost_usd
FROM observations WHERE trace_id = ? ORDER BY start_time ASC`, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Observation
	for rows.Next() {
		var o domain.Observation
		var attrJSON string
		if err := rows.Scan(
			&o.ID, &o.TraceID, &o.ParentObservationID, &o.ProjectID, &o.Type, &o.Name, &o.Model, &o.Provider,
			&o.Input, &o.Output, &attrJSON, &o.Status, &o.StatusMessage,
			&o.StartTime, &o.EndTime, &o.LatencyMs, &o.TTFTMs,
			&o.InputTokens, &o.OutputTokens, &o.CachedTokens, &o.ReasoningTokens, &o.CostUSD,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(attrJSON), &o.Attributes)
		if o.Attributes == nil {
			o.Attributes = map[string]any{}
		}
		res = append(res, o)
	}
	return res, nil
}

// --- Scores ---

func (s *Store) SaveScore(ctx context.Context, sc *domain.Score) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO scores (
	id, project_id, trace_id, observation_id, experiment_id, experiment_run_id, evaluator_id,
	name, data_type, value_numeric, value_string, passed, reasoning, source, author, created_at, outcome, evaluator_version
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sc.ID, sc.ProjectID, sc.TraceID, sc.ObservationID, sc.ExperimentID, sc.ExperimentRunID, sc.EvaluatorID,
		sc.Name, sc.DataType, sc.ValueNumeric, sc.ValueString, boolToInt(sc.Passed), sc.Reasoning, sc.Source, sc.Author, sc.CreatedAt, sc.Outcome, sc.EvaluatorVersion,
	)
	return err
}

func (s *Store) queryScores(ctx context.Context, query string, args ...any) ([]domain.Score, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Score
	for rows.Next() {
		var sc domain.Score
		var passed int
		if err := rows.Scan(
			&sc.ID, &sc.ProjectID, &sc.TraceID, &sc.ObservationID, &sc.ExperimentID, &sc.ExperimentRunID, &sc.EvaluatorID,
			&sc.Name, &sc.DataType, &sc.ValueNumeric, &sc.ValueString, &passed, &sc.Reasoning, &sc.Source, &sc.Author, &sc.CreatedAt, &sc.Outcome, &sc.EvaluatorVersion,
		); err != nil {
			return nil, err
		}
		sc.Passed = passed == 1
		sc.Outcome = sc.EffectiveOutcome()
		if !sc.Valid() {
			sc.Passed = false
		}
		res = append(res, sc)
	}
	return res, nil
}

func (s *Store) ListScoresByTrace(ctx context.Context, traceID string) ([]domain.Score, error) {
	return s.queryScores(ctx, `
SELECT id, project_id, trace_id, observation_id, experiment_id, experiment_run_id, evaluator_id,
	name, data_type, value_numeric, value_string, passed, reasoning, source, author, created_at, outcome, evaluator_version
FROM scores WHERE trace_id = ? ORDER BY created_at DESC`, traceID)
}

func (s *Store) ListScoresByExperiment(ctx context.Context, experimentID string) ([]domain.Score, error) {
	return s.queryScores(ctx, `
SELECT id, project_id, trace_id, observation_id, experiment_id, experiment_run_id, evaluator_id,
	name, data_type, value_numeric, value_string, passed, reasoning, source, author, created_at, outcome, evaluator_version
FROM scores WHERE experiment_id = ? ORDER BY created_at DESC`, experimentID)
}

func (s *Store) ListAllScores(ctx context.Context, projectID string) ([]domain.Score, error) {
	if projectID == "" {
		return s.queryScores(ctx, `
SELECT id, project_id, trace_id, observation_id, experiment_id, experiment_run_id, evaluator_id,
	name, data_type, value_numeric, value_string, passed, reasoning, source, author, created_at, outcome, evaluator_version
FROM scores ORDER BY created_at DESC`)
	}
	return s.queryScores(ctx, `
SELECT id, project_id, trace_id, observation_id, experiment_id, experiment_run_id, evaluator_id,
	name, data_type, value_numeric, value_string, passed, reasoning, source, author, created_at, outcome, evaluator_version
FROM scores WHERE project_id = ? ORDER BY created_at DESC`, projectID)
}

// --- Datasets ---

func (s *Store) CreateDataset(ctx context.Context, ds *domain.Dataset) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO datasets (id, project_id, name, description, version, tags_json, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ds.ID, ds.ProjectID, ds.Name, ds.Description, ds.Version, marshalJSON(ds.Tags, "[]"), ds.CreatedAt, ds.UpdatedAt,
	)
	return err
}

func (s *Store) ListDatasets(ctx context.Context, projectID string) ([]domain.Dataset, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT d.id, d.project_id, d.name, d.description, d.version, d.tags_json, d.created_at, d.updated_at,
	(SELECT COUNT(*) FROM dataset_items i WHERE i.dataset_id = d.id) as item_count
FROM datasets d WHERE d.project_id = ? ORDER BY d.created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Dataset
	for rows.Next() {
		var d domain.Dataset
		var tagsJSON string
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Name, &d.Description, &d.Version, &tagsJSON, &d.CreatedAt, &d.UpdatedAt, &d.ItemCount); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tagsJSON), &d.Tags)
		if d.Tags == nil {
			d.Tags = []string{}
		}
		res = append(res, d)
	}
	return res, nil
}

func (s *Store) GetDataset(ctx context.Context, id string) (*domain.Dataset, error) {
	var d domain.Dataset
	var tagsJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT d.id, d.project_id, d.name, d.description, d.version, d.tags_json, d.created_at, d.updated_at,
	(SELECT COUNT(*) FROM dataset_items i WHERE i.dataset_id = d.id)
FROM datasets d WHERE d.id = ?`, id).Scan(
		&d.ID, &d.ProjectID, &d.Name, &d.Description, &d.Version, &tagsJSON, &d.CreatedAt, &d.UpdatedAt, &d.ItemCount,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(tagsJSON), &d.Tags)
	if d.Tags == nil {
		d.Tags = []string{}
	}
	return &d, nil
}

func (s *Store) DeleteDataset(ctx context.Context, id string) error {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM dataset_items WHERE dataset_id = ?`, id)
	_, err := s.db.ExecContext(ctx, `DELETE FROM datasets WHERE id = ?`, id)
	return err
}

func (s *Store) CreateDatasetItem(ctx context.Context, item *domain.DatasetItem) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO dataset_items (id, dataset_id, input, expected_output, expected_trajectory_json, metadata_json, source_trace_id, created_at, case_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.DatasetID, item.Input, item.ExpectedOutput,
		marshalJSON(item.ExpectedTrajectory, "[]"), marshalJSON(item.Metadata, "{}"),
		item.SourceTraceID, item.CreatedAt, marshalJSON(item.Spec, "{}"),
	)
	return err
}

func (s *Store) ListDatasetItems(ctx context.Context, datasetID string) ([]domain.DatasetItem, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, dataset_id, input, expected_output, expected_trajectory_json, metadata_json, source_trace_id, created_at, case_json
FROM dataset_items WHERE dataset_id = ? ORDER BY created_at ASC`, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.DatasetItem
	for rows.Next() {
		var it domain.DatasetItem
		var trajJSON, metaJSON, spec string
		if err := rows.Scan(&it.ID, &it.DatasetID, &it.Input, &it.ExpectedOutput, &trajJSON, &metaJSON, &it.SourceTraceID, &it.CreatedAt, &spec); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(spec), &it.Spec); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(trajJSON), &it.ExpectedTrajectory)
		_ = json.Unmarshal([]byte(metaJSON), &it.Metadata)
		if it.ExpectedTrajectory == nil {
			it.ExpectedTrajectory = []string{}
		}
		if it.Metadata == nil {
			it.Metadata = map[string]any{}
		}
		// Old trace promotions did not distinguish observed answers from reviewed gold.
		if it.Spec.Review == "" && it.SourceTraceID != "" {
			it.Spec.Review = "pending"
		}
		res = append(res, it)
	}
	return res, rows.Err()
}

func (s *Store) DeleteDatasetItem(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dataset_items WHERE id = ?`, id)
	return err
}

// --- Evaluators ---

func (s *Store) CreateEvaluator(ctx context.Context, ev *domain.Evaluator) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO evaluators (id, project_id, name, metric_key, category, type, description, config_json, pass_threshold, enabled, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.ID, ev.ProjectID, ev.Name, ev.MetricKey, ev.Category, ev.Type, ev.Description,
		marshalJSON(ev.Config, "{}"), ev.PassThreshold, boolToInt(ev.Enabled), ev.CreatedAt,
	)
	return err
}

func (s *Store) UpdateEvaluator(ctx context.Context, ev *domain.Evaluator) error {
	return s.CreateEvaluator(ctx, ev)
}

func (s *Store) ListEvaluators(ctx context.Context, projectID string) ([]domain.Evaluator, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, metric_key, category, type, description, config_json, pass_threshold, enabled, created_at
FROM evaluators WHERE project_id = ? ORDER BY category ASC, created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Evaluator
	for rows.Next() {
		var ev domain.Evaluator
		var cfgJSON string
		var enabled int
		if err := rows.Scan(&ev.ID, &ev.ProjectID, &ev.Name, &ev.MetricKey, &ev.Category, &ev.Type, &ev.Description, &cfgJSON, &ev.PassThreshold, &enabled, &ev.CreatedAt); err != nil {
			return nil, err
		}
		ev.Enabled = enabled == 1
		_ = json.Unmarshal([]byte(cfgJSON), &ev.Config)
		if ev.Config == nil {
			ev.Config = map[string]any{}
		}
		res = append(res, ev)
	}
	return res, nil
}

func (s *Store) GetEvaluator(ctx context.Context, id string) (*domain.Evaluator, error) {
	var ev domain.Evaluator
	var cfgJSON string
	var enabled int
	err := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, metric_key, category, type, description, config_json, pass_threshold, enabled, created_at
FROM evaluators WHERE id = ?`, id).Scan(
		&ev.ID, &ev.ProjectID, &ev.Name, &ev.MetricKey, &ev.Category, &ev.Type, &ev.Description, &cfgJSON, &ev.PassThreshold, &enabled, &ev.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	ev.Enabled = enabled == 1
	_ = json.Unmarshal([]byte(cfgJSON), &ev.Config)
	if ev.Config == nil {
		ev.Config = map[string]any{}
	}
	return &ev, nil
}

func (s *Store) DeleteEvaluator(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM evaluators WHERE id = ?`, id)
	return err
}

// --- Agent Targets ---

func (s *Store) CreateTarget(ctx context.Context, t *domain.AgentTarget) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO agent_targets (id, project_id, name, type, endpoint_url, model, prompt_version, system_prompt, config_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.Name, t.Type, t.EndpointURL, t.Model, t.PromptVersion, t.SystemPrompt, marshalJSON(t.Config, "{}"), t.CreatedAt,
	)
	return err
}

func (s *Store) UpdateTarget(ctx context.Context, t *domain.AgentTarget) error {
	return s.CreateTarget(ctx, t)
}

func (s *Store) ListTargets(ctx context.Context, projectID string) ([]domain.AgentTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, type, endpoint_url, model, prompt_version, system_prompt, config_json, created_at
FROM agent_targets WHERE project_id = ? ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.AgentTarget
	for rows.Next() {
		var t domain.AgentTarget
		var cfgJSON string
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Name, &t.Type, &t.EndpointURL, &t.Model, &t.PromptVersion, &t.SystemPrompt, &cfgJSON, &t.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(cfgJSON), &t.Config)
		if t.Config == nil {
			t.Config = map[string]any{}
		}
		res = append(res, t)
	}
	return res, nil
}

func (s *Store) GetTarget(ctx context.Context, id string) (*domain.AgentTarget, error) {
	var t domain.AgentTarget
	var cfgJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, type, endpoint_url, model, prompt_version, system_prompt, config_json, created_at
FROM agent_targets WHERE id = ?`, id).Scan(
		&t.ID, &t.ProjectID, &t.Name, &t.Type, &t.EndpointURL, &t.Model, &t.PromptVersion, &t.SystemPrompt, &cfgJSON, &t.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(cfgJSON), &t.Config)
	if t.Config == nil {
		t.Config = map[string]any{}
	}
	return &t, nil
}

func (s *Store) DeleteTarget(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM agent_targets WHERE id = ?`, id)
	return err
}

// --- Experiments ---

func (s *Store) CreateExperiment(ctx context.Context, e *domain.Experiment) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO experiments (
	id, project_id, name, description, dataset_id, dataset_name, target_id, target_name,
	prompt_version, evaluator_ids_json, trials_per_item, concurrency,
	status, total_runs, completed_runs, summary_json, created_at, completed_at, snapshot_hash, snapshot_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.ProjectID, e.Name, e.Description, e.DatasetID, e.DatasetName, e.TargetID, e.TargetName,
		e.PromptVersion, marshalJSON(e.EvaluatorIDs, "[]"), e.TrialsPerItem, e.Concurrency,
		e.Status, e.TotalRuns, e.CompletedRuns, marshalJSON(e.Summary, "{}"), e.CreatedAt, e.CompletedAt, e.SnapshotHash, marshalJSON(e.Snapshot, "null"),
	)
	return err
}

func (s *Store) UpdateExperiment(ctx context.Context, e *domain.Experiment) error {
	_, err := s.db.ExecContext(ctx, "UPDATE experiments SET status=?,total_runs=?,completed_runs=?,summary_json=?,completed_at=? WHERE id=?", e.Status, e.TotalRuns, e.CompletedRuns, marshalJSON(e.Summary, "{}"), e.CompletedAt, e.ID)
	return err
}

func scanExperiment(scanner interface{ Scan(...any) error }) (domain.Experiment, error) {
	var e domain.Experiment
	var evalIDsJSON, summaryJSON string
	var snapshot string
	var completedAt sql.NullTime
	err := scanner.Scan(
		&e.ID, &e.ProjectID, &e.Name, &e.Description, &e.DatasetID, &e.DatasetName, &e.TargetID, &e.TargetName,
		&e.PromptVersion, &evalIDsJSON, &e.TrialsPerItem, &e.Concurrency,
		&e.Status, &e.TotalRuns, &e.CompletedRuns, &summaryJSON, &e.CreatedAt, &completedAt, &e.SnapshotHash, &snapshot,
	)
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(snapshot), &e.Snapshot); err != nil {
		return e, err
	}
	if completedAt.Valid {
		t := completedAt.Time
		e.CompletedAt = &t
	}
	_ = json.Unmarshal([]byte(evalIDsJSON), &e.EvaluatorIDs)
	_ = json.Unmarshal([]byte(summaryJSON), &e.Summary)
	if e.EvaluatorIDs == nil {
		e.EvaluatorIDs = []string{}
	}
	if e.Summary.MetricAverages == nil {
		e.Summary.MetricAverages = map[string]float64{}
	}
	if e.Summary.PassRates == nil {
		e.Summary.PassRates = map[string]float64{}
	}
	return e, nil
}

func (s *Store) ListExperiments(ctx context.Context, projectID string) ([]domain.Experiment, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, description, dataset_id, dataset_name, target_id, target_name,
	prompt_version, evaluator_ids_json, trials_per_item, concurrency,
	status, total_runs, completed_runs, summary_json, created_at, completed_at, snapshot_hash, 'null'
FROM experiments WHERE project_id = ? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.Experiment
	for rows.Next() {
		e, err := scanExperiment(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, e)
	}
	return res, nil
}

func (s *Store) GetExperiment(ctx context.Context, id string) (*domain.Experiment, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, description, dataset_id, dataset_name, target_id, target_name,
	prompt_version, evaluator_ids_json, trials_per_item, concurrency,
	status, total_runs, completed_runs, summary_json, created_at, completed_at, snapshot_hash, snapshot_json
FROM experiments WHERE id = ?`, id)
	e, err := scanExperiment(row)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Store) DeleteExperiment(ctx context.Context, id string) error {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM experiment_runs WHERE experiment_id = ?`, id)
	_, err := s.db.ExecContext(ctx, `DELETE FROM experiments WHERE id = ?`, id)
	return err
}

func (s *Store) SaveExperimentRun(ctx context.Context, r *domain.ExperimentRun) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO experiment_runs (
	id, experiment_id, dataset_item_id, trial_index, trace_id,
	input, expected_output, actual_output, status, passed, latency_ms, cost_usd, tokens, created_at, arm, evidence_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.ExperimentID, r.DatasetItemID, r.TrialIndex, r.TraceID,
		r.Input, r.ExpectedOutput, r.ActualOutput, r.Status, boolToInt(r.Passed), r.LatencyMs, r.CostUSD, r.Tokens, r.CreatedAt, r.Arm, marshalJSON(r.Evidence, "null"),
	)
	return err
}

func (s *Store) ListExperimentRuns(ctx context.Context, experimentID string) ([]domain.ExperimentRun, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, experiment_id, dataset_item_id, trial_index, trace_id,
	input, expected_output, actual_output, status, passed, latency_ms, cost_usd, tokens, created_at, arm, evidence_json
FROM experiment_runs WHERE experiment_id = ? ORDER BY dataset_item_id ASC, trial_index ASC`, experimentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.ExperimentRun
	for rows.Next() {
		var r domain.ExperimentRun
		var passed int
		var evidence string
		if err := rows.Scan(
			&r.ID, &r.ExperimentID, &r.DatasetItemID, &r.TrialIndex, &r.TraceID,
			&r.Input, &r.ExpectedOutput, &r.ActualOutput, &r.Status, &passed, &r.LatencyMs, &r.CostUSD, &r.Tokens, &r.CreatedAt, &r.Arm, &evidence,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(evidence), &r.Evidence); err != nil {
			return nil, err
		}
		r.Passed = passed == 1
		res = append(res, r)
	}
	allScores, _ := s.ListScoresByExperiment(ctx, experimentID)
	scoreMap := map[string][]domain.Score{}
	for _, sc := range allScores {
		key := sc.ExperimentRunID
		if key == "" {
			key = sc.TraceID
		}
		scoreMap[key] = append(scoreMap[key], sc)
	}
	for i := range res {
		if scs, ok := scoreMap[res[i].ID]; ok {
			res[i].Scores = scs
		} else if scs, ok := scoreMap[res[i].TraceID]; ok {
			res[i].Scores = scs
		}
	}
	return res, nil
}

// --- Annotation Queues & Tasks ---

func (s *Store) CreateAnnotationQueue(ctx context.Context, q *domain.AnnotationQueue) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO annotation_queues (id, project_id, name, description, rubric_metrics_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		q.ID, q.ProjectID, q.Name, q.Description, marshalJSON(q.RubricMetrics, "[]"), q.CreatedAt,
	)
	return err
}

func (s *Store) ListAnnotationQueues(ctx context.Context, projectID string) ([]domain.AnnotationQueue, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT q.id, q.project_id, q.name, q.description, q.rubric_metrics_json, q.created_at,
	(SELECT COUNT(*) FROM annotation_tasks t WHERE t.queue_id = q.id AND t.status = 'PENDING'),
	(SELECT COUNT(*) FROM annotation_tasks t WHERE t.queue_id = q.id AND t.status = 'COMPLETED')
FROM annotation_queues q WHERE q.project_id = ? ORDER BY q.created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.AnnotationQueue
	for rows.Next() {
		var q domain.AnnotationQueue
		var metricsJSON string
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &metricsJSON, &q.CreatedAt, &q.PendingCount, &q.CompletedCount); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(metricsJSON), &q.RubricMetrics)
		if q.RubricMetrics == nil {
			q.RubricMetrics = []string{}
		}
		res = append(res, q)
	}
	return res, nil
}

func (s *Store) GetAnnotationQueue(ctx context.Context, id string) (*domain.AnnotationQueue, error) {
	var q domain.AnnotationQueue
	var metricsJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT q.id, q.project_id, q.name, q.description, q.rubric_metrics_json, q.created_at,
	(SELECT COUNT(*) FROM annotation_tasks t WHERE t.queue_id = q.id AND t.status = 'PENDING'),
	(SELECT COUNT(*) FROM annotation_tasks t WHERE t.queue_id = q.id AND t.status = 'COMPLETED')
FROM annotation_queues q WHERE q.id = ?`, id).Scan(
		&q.ID, &q.ProjectID, &q.Name, &q.Description, &metricsJSON, &q.CreatedAt, &q.PendingCount, &q.CompletedCount,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(metricsJSON), &q.RubricMetrics)
	return &q, nil
}

func (s *Store) CreateAnnotationTask(ctx context.Context, t *domain.AnnotationTask) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO annotation_tasks (
	id, queue_id, trace_id, status, assignee, rubric_scores_json, passed, corrected_output, notes, promoted_dataset_id, created_at, completed_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.QueueID, t.TraceID, t.Status, t.Assignee, marshalJSON(t.RubricScores, "{}"),
		boolToInt(t.Passed), t.CorrectedOutput, t.Notes, t.PromotedDatasetID, t.CreatedAt, t.CompletedAt,
	)
	return err
}

func (s *Store) UpdateAnnotationTask(ctx context.Context, t *domain.AnnotationTask) error {
	return s.CreateAnnotationTask(ctx, t)
}

func scanAnnotationTask(scanner interface{ Scan(...any) error }) (domain.AnnotationTask, error) {
	var t domain.AnnotationTask
	var scoresJSON string
	var passed int
	var completedAt sql.NullTime
	err := scanner.Scan(
		&t.ID, &t.QueueID, &t.TraceID, &t.Status, &t.Assignee, &scoresJSON,
		&passed, &t.CorrectedOutput, &t.Notes, &t.PromotedDatasetID, &t.CreatedAt, &completedAt,
	)
	if err != nil {
		return t, err
	}
	t.Passed = passed == 1
	if completedAt.Valid {
		ct := completedAt.Time
		t.CompletedAt = &ct
	}
	_ = json.Unmarshal([]byte(scoresJSON), &t.RubricScores)
	if t.RubricScores == nil {
		t.RubricScores = map[string]float64{}
	}
	return t, nil
}

func (s *Store) ListAnnotationTasks(ctx context.Context, queueID string) ([]domain.AnnotationTask, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, queue_id, trace_id, status, assignee, rubric_scores_json, passed, corrected_output, notes, promoted_dataset_id, created_at, completed_at
FROM annotation_tasks WHERE queue_id = ? ORDER BY CASE status WHEN 'PENDING' THEN 0 ELSE 1 END, created_at ASC`, queueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.AnnotationTask
	for rows.Next() {
		t, err := scanAnnotationTask(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, t)
	}
	return res, nil
}

func (s *Store) GetAnnotationTask(ctx context.Context, id string) (*domain.AnnotationTask, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, queue_id, trace_id, status, assignee, rubric_scores_json, passed, corrected_output, notes, promoted_dataset_id, created_at, completed_at
FROM annotation_tasks WHERE id = ?`, id)
	t, err := scanAnnotationTask(row)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// --- Online Eval Rules ---

func (s *Store) CreateOnlineRule(ctx context.Context, r *domain.OnlineEvalRule) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO online_eval_rules (
	id, project_id, name, enabled, sample_rate, filter_agent_version, filter_status,
	evaluator_ids_json, alert_threshold, hit_count, alert_count, last_triggered_at, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.ProjectID, r.Name, boolToInt(r.Enabled), r.SampleRate, r.FilterAgentVersion, r.FilterStatus,
		marshalJSON(r.EvaluatorIDs, "[]"), r.AlertThreshold, r.HitCount, r.AlertCount, r.LastTriggeredAt, r.CreatedAt,
	)
	return err
}

func (s *Store) UpdateOnlineRule(ctx context.Context, r *domain.OnlineEvalRule) error {
	return s.CreateOnlineRule(ctx, r)
}

func scanOnlineRule(scanner interface{ Scan(...any) error }) (domain.OnlineEvalRule, error) {
	var r domain.OnlineEvalRule
	var enabled int
	var evalIDsJSON string
	var lastTrig sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.ProjectID, &r.Name, &enabled, &r.SampleRate, &r.FilterAgentVersion, &r.FilterStatus,
		&evalIDsJSON, &r.AlertThreshold, &r.HitCount, &r.AlertCount, &lastTrig, &r.CreatedAt,
	)
	if err != nil {
		return r, err
	}
	r.Enabled = enabled == 1
	if lastTrig.Valid {
		t := lastTrig.Time
		r.LastTriggeredAt = &t
	}
	_ = json.Unmarshal([]byte(evalIDsJSON), &r.EvaluatorIDs)
	if r.EvaluatorIDs == nil {
		r.EvaluatorIDs = []string{}
	}
	return r, nil
}

func (s *Store) ListOnlineRules(ctx context.Context, projectID string) ([]domain.OnlineEvalRule, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, enabled, sample_rate, filter_agent_version, filter_status,
	evaluator_ids_json, alert_threshold, hit_count, alert_count, last_triggered_at, created_at
FROM online_eval_rules WHERE project_id = ? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.OnlineEvalRule
	for rows.Next() {
		r, err := scanOnlineRule(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, r)
	}
	return res, nil
}

func (s *Store) GetOnlineRule(ctx context.Context, id string) (*domain.OnlineEvalRule, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, enabled, sample_rate, filter_agent_version, filter_status,
	evaluator_ids_json, alert_threshold, hit_count, alert_count, last_triggered_at, created_at
FROM online_eval_rules WHERE id = ?`, id)
	r, err := scanOnlineRule(row)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) DeleteOnlineRule(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM online_eval_rules WHERE id = ?`, id)
	return err
}

// --- Settings ---

func (s *Store) GetJudgeSettings(ctx context.Context) (*domain.JudgeSettings, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM kv_settings WHERE key = 'judge_settings'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return &domain.JudgeSettings{
			Provider:       "openai_compatible",
			BaseURL:        "https://api.openai.com/v1",
			Model:          "gpt-4o-mini",
			HasAPIKey:      false,
			UseCoT:         true,
			UseEscapeHatch: true,
			PositionSwap:   true,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var st domain.JudgeSettings
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, err
	}
	st.HasAPIKey = st.APIKey != ""
	return &st, nil
}

func (s *Store) SaveJudgeSettings(ctx context.Context, st *domain.JudgeSettings) error {
	st.HasAPIKey = st.APIKey != ""
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO kv_settings (key, value_json) VALUES ('judge_settings', ?)`, marshalJSON(st, "{}"))
	return err
}

// --- Hosted System Prompts ---

func (s *Store) CreatePrompt(ctx context.Context, p *domain.PromptAsset, firstVer *domain.PromptVersion) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
INSERT INTO prompts (id, project_id, name, slug, description, tags_json, active_version, latest_version, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.ProjectID, p.Name, p.Slug, p.Description, marshalJSON(p.Tags, "[]"),
		p.ActiveVersion, p.LatestVersion, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if firstVer != nil {
		_, err = tx.ExecContext(ctx, `
INSERT INTO prompt_versions (id, prompt_id, version, content, variables_json, model_hint, commit_message, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			firstVer.ID, firstVer.PromptID, firstVer.Version, firstVer.Content,
			marshalJSON(firstVer.Variables, "[]"), firstVer.ModelHint, firstVer.CommitMessage, firstVer.CreatedAt,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) UpdatePrompt(ctx context.Context, p *domain.PromptAsset) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE prompts SET name=?, slug=?, description=?, tags_json=?, active_version=?, latest_version=?, updated_at=?
WHERE id=?`,
		p.Name, p.Slug, p.Description, marshalJSON(p.Tags, "[]"),
		p.ActiveVersion, p.LatestVersion, p.UpdatedAt, p.ID,
	)
	return err
}

func (s *Store) DeletePrompt(ctx context.Context, id string) error {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM prompt_versions WHERE prompt_id = ?`, id)
	_, err := s.db.ExecContext(ctx, `DELETE FROM prompts WHERE id = ?`, id)
	return err
}

func (s *Store) CreatePromptVersion(ctx context.Context, v *domain.PromptVersion) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO prompt_versions (id, prompt_id, version, content, variables_json, model_hint, commit_message, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.PromptID, v.Version, v.Content, marshalJSON(v.Variables, "[]"),
		v.ModelHint, v.CommitMessage, v.CreatedAt,
	)
	return err
}

func (s *Store) ListPromptVersions(ctx context.Context, promptID string) ([]domain.PromptVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, prompt_id, version, content, variables_json, model_hint, commit_message, created_at
FROM prompt_versions WHERE prompt_id = ? ORDER BY version DESC`, promptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.PromptVersion
	for rows.Next() {
		var v domain.PromptVersion
		var varsJSON string
		if err := rows.Scan(&v.ID, &v.PromptID, &v.Version, &v.Content, &varsJSON, &v.ModelHint, &v.CommitMessage, &v.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(varsJSON), &v.Variables)
		if v.Variables == nil {
			v.Variables = []string{}
		}
		res = append(res, v)
	}
	return res, nil
}

func (s *Store) hydratePrompt(ctx context.Context, p *domain.PromptAsset) {
	vers, err := s.ListPromptVersions(ctx, p.ID)
	if err != nil {
		return
	}
	p.Versions = vers
	for _, v := range vers {
		if v.Version == p.ActiveVersion {
			p.ActiveContent = v.Content
			p.Variables = v.Variables
			break
		}
	}
	if p.ActiveContent == "" && len(vers) > 0 {
		p.ActiveContent = vers[0].Content
		p.Variables = vers[0].Variables
	}
}

func (s *Store) ListPrompts(ctx context.Context, projectID string) ([]domain.PromptAsset, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, slug, description, tags_json, active_version, latest_version, created_at, updated_at
FROM prompts WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.PromptAsset
	for rows.Next() {
		var p domain.PromptAsset
		var tagsJSON string
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.Name, &p.Slug, &p.Description, &tagsJSON, &p.ActiveVersion, &p.LatestVersion, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
		if p.Tags == nil {
			p.Tags = []string{}
		}
		res = append(res, p)
	}
	for i := range res {
		s.hydratePrompt(ctx, &res[i])
	}
	return res, nil
}

func (s *Store) GetPrompt(ctx context.Context, id string) (*domain.PromptAsset, error) {
	var p domain.PromptAsset
	var tagsJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, description, tags_json, active_version, latest_version, created_at, updated_at
FROM prompts WHERE id = ?`, id).Scan(
		&p.ID, &p.ProjectID, &p.Name, &p.Slug, &p.Description, &tagsJSON, &p.ActiveVersion, &p.LatestVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
	if p.Tags == nil {
		p.Tags = []string{}
	}
	s.hydratePrompt(ctx, &p)
	return &p, nil
}

func (s *Store) GetPromptBySlug(ctx context.Context, projectID, slug string) (*domain.PromptAsset, error) {
	var p domain.PromptAsset
	var tagsJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, description, tags_json, active_version, latest_version, created_at, updated_at
FROM prompts WHERE project_id = ? AND slug = ?`, projectID, slug).Scan(
		&p.ID, &p.ProjectID, &p.Name, &p.Slug, &p.Description, &tagsJSON, &p.ActiveVersion, &p.LatestVersion, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
	if p.Tags == nil {
		p.Tags = []string{}
	}
	s.hydratePrompt(ctx, &p)
	return &p, nil
}

// --- Hosted Skills ---

func (s *Store) SaveSkill(ctx context.Context, sk *domain.SkillAsset) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO skills (
	id, project_id, name, slug, version, description, category, tags_json,
	skill_md, resources_json, required_tools_json, enabled, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sk.ID, sk.ProjectID, sk.Name, sk.Slug, sk.Version, sk.Description, sk.Category,
		marshalJSON(sk.Tags, "[]"), sk.SkillMD, marshalJSON(sk.Resources, "{}"),
		marshalJSON(sk.RequiredTools, "[]"), boolToInt(sk.Enabled), sk.CreatedAt, sk.UpdatedAt,
	)
	return err
}

func (s *Store) DeleteSkill(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM skills WHERE id = ?`, id)
	return err
}

func scanSkill(scanner interface{ Scan(...any) error }) (domain.SkillAsset, error) {
	var sk domain.SkillAsset
	var tagsJSON, resJSON, toolsJSON string
	var enabled int
	err := scanner.Scan(
		&sk.ID, &sk.ProjectID, &sk.Name, &sk.Slug, &sk.Version, &sk.Description, &sk.Category,
		&tagsJSON, &sk.SkillMD, &resJSON, &toolsJSON, &enabled, &sk.CreatedAt, &sk.UpdatedAt,
	)
	if err != nil {
		return sk, err
	}
	sk.Enabled = enabled == 1
	_ = json.Unmarshal([]byte(tagsJSON), &sk.Tags)
	_ = json.Unmarshal([]byte(resJSON), &sk.Resources)
	_ = json.Unmarshal([]byte(toolsJSON), &sk.RequiredTools)
	if sk.Tags == nil {
		sk.Tags = []string{}
	}
	if sk.Resources == nil {
		sk.Resources = map[string]string{}
	}
	if sk.RequiredTools == nil {
		sk.RequiredTools = []string{}
	}
	return sk, nil
}

func (s *Store) ListSkills(ctx context.Context, projectID string) ([]domain.SkillAsset, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, slug, version, description, category, tags_json,
	skill_md, resources_json, required_tools_json, enabled, created_at, updated_at
FROM skills WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.SkillAsset
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, sk)
	}
	return res, nil
}

func (s *Store) GetSkill(ctx context.Context, id string) (*domain.SkillAsset, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, version, description, category, tags_json,
	skill_md, resources_json, required_tools_json, enabled, created_at, updated_at
FROM skills WHERE id = ?`, id)
	sk, err := scanSkill(row)
	if err != nil {
		return nil, err
	}
	return &sk, nil
}

func (s *Store) GetSkillBySlug(ctx context.Context, projectID, slug string) (*domain.SkillAsset, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, version, description, category, tags_json,
	skill_md, resources_json, required_tools_json, enabled, created_at, updated_at
FROM skills WHERE project_id = ? AND slug = ?`, projectID, slug)
	sk, err := scanSkill(row)
	if err != nil {
		return nil, err
	}
	return &sk, nil
}

// --- Hosted MCP Servers ---

func (s *Store) SaveMCPServer(ctx context.Context, m *domain.MCPServer) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR REPLACE INTO mcp_servers (
	id, project_id, name, slug, description, version, transport, endpoint_url,
	command, args_json, headers_json, env_json, tools_json, enabled,
	health_status, last_error, last_checked_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ProjectID, m.Name, m.Slug, m.Description, m.Version, m.Transport, m.EndpointURL,
		m.Command, marshalJSON(m.Args, "[]"), marshalJSON(m.Headers, "{}"), marshalJSON(m.Env, "{}"),
		marshalJSON(m.Tools, "[]"), boolToInt(m.Enabled), m.HealthStatus, m.LastError,
		m.LastCheckedAt, m.CreatedAt, m.UpdatedAt,
	)
	return err
}

// Only publish a probe for the configuration that was actually checked.
func (s *Store) SaveMCPProbe(ctx context.Context, m *domain.MCPServer, previous time.Time) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE mcp_servers SET tools_json=?,health_status=?,last_error=?,last_checked_at=?,updated_at=? WHERE id=? AND project_id=? AND updated_at=?`, marshalJSON(m.Tools, "[]"), m.HealthStatus, m.LastError, m.LastCheckedAt, m.UpdatedAt, m.ID, m.ProjectID, previous)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) DeleteMCPServer(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mcp_servers WHERE id = ?`, id)
	return err
}

func scanMCPServer(scanner interface{ Scan(...any) error }) (domain.MCPServer, error) {
	var m domain.MCPServer
	var argsJSON, headersJSON, envJSON, toolsJSON string
	var enabled int
	var lastChecked sql.NullTime
	err := scanner.Scan(
		&m.ID, &m.ProjectID, &m.Name, &m.Slug, &m.Description, &m.Version, &m.Transport, &m.EndpointURL,
		&m.Command, &argsJSON, &headersJSON, &envJSON, &toolsJSON, &enabled,
		&m.HealthStatus, &m.LastError, &lastChecked, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return m, err
	}
	m.Enabled = enabled == 1
	if lastChecked.Valid {
		t := lastChecked.Time
		m.LastCheckedAt = &t
	}
	_ = json.Unmarshal([]byte(argsJSON), &m.Args)
	_ = json.Unmarshal([]byte(headersJSON), &m.Headers)
	_ = json.Unmarshal([]byte(envJSON), &m.Env)
	_ = json.Unmarshal([]byte(toolsJSON), &m.Tools)
	if m.Args == nil {
		m.Args = []string{}
	}
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	if m.Env == nil {
		m.Env = map[string]string{}
	}
	if m.Tools == nil {
		m.Tools = []domain.MCPToolDef{}
	}
	return m, nil
}

func (s *Store) ListMCPServers(ctx context.Context, projectID string) ([]domain.MCPServer, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, project_id, name, slug, description, version, transport, endpoint_url,
	command, args_json, headers_json, env_json, tools_json, enabled,
	health_status, last_error, last_checked_at, created_at, updated_at
FROM mcp_servers WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []domain.MCPServer
	for rows.Next() {
		m, err := scanMCPServer(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, nil
}

func (s *Store) GetMCPServer(ctx context.Context, id string) (*domain.MCPServer, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, description, version, transport, endpoint_url,
	command, args_json, headers_json, env_json, tools_json, enabled,
	health_status, last_error, last_checked_at, created_at, updated_at
FROM mcp_servers WHERE id = ?`, id)
	m, err := scanMCPServer(row)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) GetMCPServerBySlug(ctx context.Context, projectID, slug string) (*domain.MCPServer, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, name, slug, description, version, transport, endpoint_url,
	command, args_json, headers_json, env_json, tools_json, enabled,
	health_status, last_error, last_checked_at, created_at, updated_at
FROM mcp_servers WHERE project_id = ? AND slug = ?`, projectID, slug)
	m, err := scanMCPServer(row)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// --- Trace Diagnoses ---

func (s *Store) SaveTraceDiagnosis(ctx context.Context, d *domain.TraceDiagnosis) error {
	now := time.Now().UTC()
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = d.CreatedAt
	}
	if d.Status == "" {
		d.Status = "OPEN"
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO trace_diagnoses (
	id, project_id, trace_id, severity, category, category_label,
	summary, root_cause, error_chain_json, evidence_json, suggestions_json,
	log_digest, analysis_source, model, status, note, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	severity=excluded.severity,
	category=excluded.category,
	category_label=excluded.category_label,
	summary=excluded.summary,
	root_cause=excluded.root_cause,
	error_chain_json=excluded.error_chain_json,
	evidence_json=excluded.evidence_json,
	suggestions_json=excluded.suggestions_json,
	log_digest=excluded.log_digest,
	analysis_source=excluded.analysis_source,
	model=excluded.model,
	status=excluded.status,
	note=excluded.note,
	updated_at=excluded.updated_at`,
		d.ID, d.ProjectID, d.TraceID, d.Severity, d.Category, d.CategoryLabel,
		d.Summary, d.RootCause,
		marshalJSON(d.ErrorChain, "[]"),
		marshalJSON(d.Evidence, "[]"),
		marshalJSON(d.Suggestions, "[]"),
		d.LogDigest, d.AnalysisSource, d.Model, d.Status, d.Note,
		d.CreatedAt, d.UpdatedAt,
	)
	return err
}

func (s *Store) UpdateTraceDiagnosis(ctx context.Context, d *domain.TraceDiagnosis) error {
	d.UpdatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
UPDATE trace_diagnoses SET status = ?, note = ?, updated_at = ? WHERE id = ?`,
		d.Status, d.Note, d.UpdatedAt, d.ID)
	return err
}

func scanTraceDiagnosis(scanner interface{ Scan(dest ...any) error }) (domain.TraceDiagnosis, error) {
	var d domain.TraceDiagnosis
	var chainJSON, evJSON, sugJSON string
	var tName, tStatus, tVer sql.NullString
	err := scanner.Scan(
		&d.ID, &d.ProjectID, &d.TraceID, &d.Severity, &d.Category, &d.CategoryLabel,
		&d.Summary, &d.RootCause, &chainJSON, &evJSON, &sugJSON,
		&d.LogDigest, &d.AnalysisSource, &d.Model, &d.Status, &d.Note,
		&d.CreatedAt, &d.UpdatedAt,
		&tName, &tStatus, &tVer,
	)
	if err != nil {
		return d, err
	}
	d.TraceName = tName.String
	d.TraceStatus = tStatus.String
	d.AgentVersion = tVer.String
	_ = json.Unmarshal([]byte(chainJSON), &d.ErrorChain)
	_ = json.Unmarshal([]byte(evJSON), &d.Evidence)
	_ = json.Unmarshal([]byte(sugJSON), &d.Suggestions)
	if d.ErrorChain == nil {
		d.ErrorChain = []string{}
	}
	if d.Evidence == nil {
		d.Evidence = []domain.DiagnosisEvidence{}
	}
	if d.Suggestions == nil {
		d.Suggestions = []domain.DiagnosisAction{}
	}
	return d, nil
}

const traceDiagnosisSelect = `
SELECT d.id, d.project_id, d.trace_id, d.severity, d.category, d.category_label,
	d.summary, d.root_cause, d.error_chain_json, d.evidence_json, d.suggestions_json,
	d.log_digest, d.analysis_source, d.model, d.status, d.note, d.created_at, d.updated_at,
	t.name, t.status, t.agent_version
FROM trace_diagnoses d
LEFT JOIN traces t ON t.id = d.trace_id`

func (s *Store) GetTraceDiagnosis(ctx context.Context, id string) (*domain.TraceDiagnosis, error) {
	row := s.db.QueryRowContext(ctx, traceDiagnosisSelect+` WHERE d.id = ?`, id)
	d, err := scanTraceDiagnosis(row)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) ListTraceDiagnosesByTrace(ctx context.Context, traceID string) ([]domain.TraceDiagnosis, error) {
	rows, err := s.db.QueryContext(ctx, traceDiagnosisSelect+` WHERE d.trace_id = ? ORDER BY d.created_at DESC`, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []domain.TraceDiagnosis{}
	for rows.Next() {
		d, err := scanTraceDiagnosis(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, d)
	}
	return res, nil
}

func (s *Store) ListTraceDiagnoses(ctx context.Context, filter domain.DiagnosisFilter) ([]domain.TraceDiagnosis, error) {
	where := []string{"d.project_id = ?"}
	args := []any{filter.ProjectID}
	if filter.TraceID != "" {
		where = append(where, "d.trace_id = ?")
		args = append(args, filter.TraceID)
	}
	if filter.Status != "" {
		where = append(where, "d.status = ?")
		args = append(args, filter.Status)
	}
	if filter.Category != "" {
		where = append(where, "d.category = ?")
		args = append(args, filter.Category)
	}
	if filter.Severity != "" {
		where = append(where, "d.severity = ?")
		args = append(args, filter.Severity)
	}
	if filter.Search != "" {
		like := "%" + filter.Search + "%"
		where = append(where, "(d.trace_id LIKE ? OR d.summary LIKE ? OR d.root_cause LIKE ? OR d.note LIKE ? OR COALESCE(t.name,'') LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := traceDiagnosisSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY d.created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []domain.TraceDiagnosis{}
	for rows.Next() {
		d, err := scanTraceDiagnosis(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, d)
	}
	return res, nil
}

func (s *Store) DeleteTraceDiagnosis(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM trace_diagnoses WHERE id = ?`, id)
	return err
}
