-- Enterprise Mode OLTP Schema (PostgreSQL 16+)
-- Stores transactional metadata: Projects, Datasets, Evaluators, Targets, Experiments, Annotations, Online Rules.

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS datasets (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    version TEXT NOT NULL DEFAULT 'v1.0',
    tags_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dataset_items (
    id TEXT PRIMARY KEY,
    dataset_id TEXT NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    input TEXT NOT NULL,
    expected_output TEXT DEFAULT '',
    expected_trajectory_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_trace_id TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS evaluators (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    metric_key TEXT NOT NULL,
    category TEXT NOT NULL,
    type TEXT NOT NULL,
    description TEXT DEFAULT '',
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    pass_threshold DOUBLE PRECISION NOT NULL DEFAULT 0.7,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agent_targets (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    endpoint_url TEXT DEFAULT '',
    model TEXT DEFAULT '',
    prompt_version TEXT DEFAULT 'v1.0',
    system_prompt TEXT DEFAULT '',
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS experiments (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    dataset_id TEXT NOT NULL REFERENCES datasets(id),
    target_id TEXT NOT NULL REFERENCES agent_targets(id),
    prompt_version TEXT DEFAULT '',
    evaluator_ids_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    trials_per_item INT NOT NULL DEFAULT 1,
    concurrency INT NOT NULL DEFAULT 4,
    status TEXT NOT NULL DEFAULT 'PENDING',
    total_runs INT NOT NULL DEFAULT 0,
    completed_runs INT NOT NULL DEFAULT 0,
    summary_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS experiment_runs (
    id TEXT PRIMARY KEY,
    experiment_id TEXT NOT NULL REFERENCES experiments(id) ON DELETE CASCADE,
    dataset_item_id TEXT NOT NULL,
    trial_index INT NOT NULL DEFAULT 1,
    trace_id TEXT DEFAULT '',
    input TEXT DEFAULT '',
    expected_output TEXT DEFAULT '',
    actual_output TEXT DEFAULT '',
    status TEXT NOT NULL DEFAULT 'OK',
    passed BOOLEAN NOT NULL DEFAULT FALSE,
    latency_ms BIGINT NOT NULL DEFAULT 0,
    cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
    tokens INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS annotation_queues (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    rubric_metrics_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS annotation_tasks (
    id TEXT PRIMARY KEY,
    queue_id TEXT NOT NULL REFERENCES annotation_queues(id) ON DELETE CASCADE,
    trace_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING',
    assignee TEXT DEFAULT 'reviewer',
    rubric_scores_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    passed BOOLEAN NOT NULL DEFAULT FALSE,
    corrected_output TEXT DEFAULT '',
    notes TEXT DEFAULT '',
    promoted_dataset_id TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS online_eval_rules (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    sample_rate DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    filter_agent_version TEXT DEFAULT '',
    filter_status TEXT DEFAULT '',
    evaluator_ids_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    alert_threshold DOUBLE PRECISION NOT NULL DEFAULT 0.7,
    hit_count INT NOT NULL DEFAULT 0,
    alert_count INT NOT NULL DEFAULT 0,
    last_triggered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
