-- Enterprise Mode OLAP Schema (ClickHouse 24+)
-- Observations-First columnar layout inspired by Langfuse v3/v4 for high-throughput Agent tracing & analytics.

CREATE DATABASE IF NOT EXISTS agenteval;

CREATE TABLE IF NOT EXISTS agenteval.traces (
    id String,
    project_id LowCardinality(String),
    session_id String,
    user_id String,
    name String,
    status LowCardinality(String),
    input String,
    output String,
    metadata_json String,
    tags Array(String),
    total_latency_ms Int64,
    ttft_ms Int64,
    input_tokens Int32,
    output_tokens Int32,
    total_tokens Int32,
    total_cost_usd Float64,
    span_count Int32,
    tool_call_count Int32,
    has_loop UInt8,
    agent_version LowCardinality(String),
    release LowCardinality(String),
    started_at DateTime64(3),
    ended_at DateTime64(3)
) ENGINE = ReplacingMergeTree(ended_at)
PARTITION BY toYYYYMM(started_at)
ORDER BY (project_id, toDate(started_at), id);

CREATE TABLE IF NOT EXISTS agenteval.observations (
    id String,
    trace_id String,
    parent_observation_id String,
    project_id LowCardinality(String),
    type LowCardinality(String),
    name String,
    model LowCardinality(String),
    provider LowCardinality(String),
    input String,
    output String,
    attributes_json String,
    status LowCardinality(String),
    status_message String,
    start_time DateTime64(3),
    end_time DateTime64(3),
    latency_ms Int64,
    ttft_ms Int64,
    input_tokens Int32,
    output_tokens Int32,
    cached_tokens Int32,
    reasoning_tokens Int32,
    cost_usd Float64
) ENGINE = ReplacingMergeTree(end_time)
PARTITION BY toYYYYMM(start_time)
ORDER BY (project_id, trace_id, start_time, id);

CREATE TABLE IF NOT EXISTS agenteval.scores (
    id String,
    project_id LowCardinality(String),
    trace_id String,
    observation_id String,
    experiment_id String,
    experiment_run_id String,
    evaluator_id String,
    name LowCardinality(String),
    data_type LowCardinality(String),
    value_numeric Float64,
    value_string String,
    passed UInt8,
    reasoning String,
    source LowCardinality(String),
    author String,
    created_at DateTime64(3)
) ENGINE = ReplacingMergeTree(created_at)
PARTITION BY toYYYYMM(created_at)
ORDER BY (project_id, name, toDate(created_at), trace_id, id);
