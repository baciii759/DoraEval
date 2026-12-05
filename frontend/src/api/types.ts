export interface Score {
  outcome?: string
  evaluator_version?: string
  id: string
  project_id: string
  trace_id: string
  observation_id?: string
  experiment_id?: string
  experiment_run_id?: string
  evaluator_id?: string
  name: string
  data_type: string
  value_numeric: number
  value_string?: string
  passed: boolean
  reasoning?: string
  source: string
  author?: string
  created_at: string
}

export interface ScoreLogItem extends Score {
  trace_name?: string
  trace_input?: string
  trace_output?: string
  agent_version?: string
}

export interface Observation {
  id: string
  trace_id: string
  parent_observation_id: string
  project_id: string
  type: 'AGENT' | 'PLAN' | 'LLM' | 'TOOL' | 'RETRIEVER' | 'GUARDRAIL' | 'EVENT' | string
  name: string
  model?: string
  provider?: string
  input: string
  output: string
  attributes: Record<string, any>
  status: string
  status_message?: string
  start_time: string
  end_time: string
  latency_ms: number
  ttft_ms: number
  input_tokens: number
  output_tokens: number
  cost_usd: number
}

export interface Trace {
  id: string
  project_id: string
  session_id: string
  user_id: string
  name: string
  status: string
  input: string
  output: string
  metadata: Record<string, any>
  tags: string[]
  total_latency_ms: number
  ttft_ms: number
  input_tokens: number
  output_tokens: number
  total_tokens: number
  total_cost_usd: number
  span_count: number
  tool_call_count: number
  has_loop: boolean
  agent_version: string
  release: string
  started_at: string
  ended_at: string
  observations?: Observation[]
  scores?: Score[]
}

export interface GraphNode {
  id: string
  label: string
  type: string
  status: string
  latency_ms: number
  tokens: number
  model?: string
  is_loop: boolean
  x: number
  y: number
}

export interface GraphEdge {
  id: string
  source: string
  target: string
  label?: string
  is_loop: boolean
  animated: boolean
}

export interface TraceGraph {
  trace_id: string
  has_loop: boolean
  loop_detail?: string
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface Dataset {
  id: string
  project_id: string
  name: string
  description: string
  version: string
  tags: string[]
  item_count: number
  created_at: string
  updated_at: string
}

export interface CaseSpec {
  turns?: string[]
  calls?: { name: string; turn?: number; arguments?: Record<string, unknown>; result?: Record<string, unknown>; status?: string }[]
  ordered?: boolean
  budget?: {tokens?: number; duration_ms?: number}
  should_trigger?: boolean
  expected_changes?: {action: 'new' | 'existing'; target_id: string; topic: string}[]
  review?: 'pending' | 'approved'
}

export type ExperimentMode = 'execute' | 'replay' | 'skill_pair'

export interface SkillReport {
  planned_pairs: number; valid_pairs: number; pair_coverage: number | null
  trigger_known: number; trigger_unknown: number
  tp: number; fp: number; fn: number; tn: number
  accuracy: number | null; precision: number | null; recall: number | null; f1: number | null; false_positive_rate: number | null
  baseline_pass_rate: number | null; candidate_pass_rate: number | null; pass_rate_delta: number | null
  improvements: number; regressions: number
  token_pairs: number; latency_pairs: number; mean_token_delta: number | null; mean_latency_delta_ms: number | null
}

export interface DatasetItem {
  spec?: CaseSpec
  id: string
  dataset_id: string
  input: string
  expected_output: string
  expected_trajectory: string[]
  metadata: Record<string, any>
  source_trace_id?: string
  created_at: string
}

export interface Evaluator {
  id: string
  project_id: string
  name: string
  metric_key: string
  category: string
  type: string
  description: string
  config: Record<string, any>
  pass_threshold: number
  enabled: boolean
  created_at: string
}

export interface AgentTarget {
  id: string
  project_id: string
  name: string
  type: string
  endpoint_url: string
  model: string
  prompt_version: string
  system_prompt: string
  config: Record<string, any>
  created_at: string
}

export interface ExperimentSummary {
  coverage?: number; effective_pass_rate?: number
  complete_groups?: number; latency_samples?: number; cost_samples?: number
  valid_runs?: number; unknown_runs?: number; error_runs?: number
  skill_report?: SkillReport
  pass_at_1: number
  pass_at_k: number
  pass_power_k: number
  trials_per_item: number
  avg_latency_ms: number
  p95_latency_ms: number
  total_tokens: number
  total_cost_usd: number
  cpst_usd: number
  success_count: number
  total_items: number
  metric_averages: Record<string, number>
  pass_rates: Record<string, number>
}

export interface Experiment {
  snapshot_hash?: string
  id: string
  project_id: string
  name: string
  description: string
  dataset_id: string
  dataset_name: string
  target_id: string
  target_name: string
  prompt_version: string
  evaluator_ids: string[]
  trials_per_item: number
  concurrency: number
  status: string
  total_runs: number
  completed_runs: number
  summary: ExperimentSummary
  created_at: string
  completed_at?: string
}

export interface ExperimentRun {
  arm?: string
  skill_evidence?: {should_trigger?: boolean | null; triggered?: boolean | null; tokens_measured: boolean; latency_measured: boolean; cost_measured?: boolean}
  id: string
  experiment_id: string
  dataset_item_id: string
  trial_index: number
  trace_id: string
  input: string
  expected_output: string
  actual_output: string
  status: string
  passed: boolean
  latency_ms: number
  cost_usd: number
  tokens: number
  scores?: Score[]
  created_at: string
}

export interface MetricDelta {
  metric: string
  baseline: number
  candidate: number
  delta: number
  status: 'IMPROVED' | 'REGRESSED' | 'UNCHANGED' | 'ADDED' | 'REMOVED' | 'INCOMPLETE' | 'CHANGED'
}

export interface ItemDiff {
  dataset_item_id: string
  input_preview: string
  expected_output: string
  diff_status: 'IMPROVED' | 'REGRESSED' | 'UNCHANGED' | 'ADDED' | 'REMOVED' | 'INCOMPLETE' | 'CHANGED'
  baseline_passed: boolean
  candidate_passed: boolean
  baseline_output: string
  candidate_output: string
  baseline_latency_ms: number
  candidate_latency_ms: number
  baseline_cost_usd: number
  candidate_cost_usd: number
  baseline_scores: Record<string, number>
  candidate_scores: Record<string, number>
  baseline_trace_id: string
  candidate_trace_id: string
  baseline_pass_rate: number
  candidate_pass_rate: number
}

export interface ExperimentCompareResult {
  baseline: Experiment
  candidate: Experiment
  metric_deltas: MetricDelta[]
  improved_count: number
  regressed_count: number
  unchanged_count: number
  item_diffs: ItemDiff[]
}

export interface GateRule {
  metric: string
  operator: string
  value: number
}

export interface GateCheckResult {
  experiment_id: string
  passed: boolean
  summary: string
  results: { rule: GateRule; actual: number | null; passed: boolean; reason?: string }[]
}

export interface CalibrationReport {
  evaluator_version?: string
  positive_count?: number
  negative_count?: number
  minimum_per_class?: number
  evaluator_id: string
  evaluator_name: string
  metric_key: string
  sample_count: number
  agreement_rate: number
  cohens_kappa: number
  status: string
  matrix: {
    true_positive: number
    true_negative: number
    false_positive: number
    false_negative: number
  }
  disagreements: {
    trace_id: string
    trace_name: string
    human_passed: boolean
    judge_passed: boolean
    human_score: number
    judge_score: number
    judge_reason: string
    human_notes: string
  }[]
}

export interface AnnotationQueue {
  id: string
  project_id: string
  name: string
  description: string
  rubric_metrics: string[]
  pending_count: number
  completed_count: number
  created_at: string
}

export interface AnnotationTask {
  id: string
  queue_id: string
  trace_id: string
  status: string
  assignee: string
  rubric_scores: Record<string, number>
  passed: boolean
  corrected_output: string
  notes: string
  promoted_dataset_id?: string
  created_at: string
  completed_at?: string
  trace?: Trace
}

export interface OnlineEvalRule {
  id: string
  project_id: string
  name: string
  enabled: boolean
  sample_rate: number
  filter_agent_version: string
  filter_status: string
  evaluator_ids: string[]
  alert_threshold: number
  hit_count: number
  alert_count: number
  last_triggered_at?: string
  created_at: string
}

export interface JudgeSettings {
  provider: string
  base_url: string
  model: string
  api_key?: string
  has_api_key: boolean
  use_cot: boolean
  use_escape_hatch: boolean
  position_swap: boolean
}

export interface OverviewMetrics {
  total_traces: number
  error_traces: number
  loop_traces: number
  avg_task_completion: number
  latest_pass_power_k: number
  p50_latency_ms: number
  p95_latency_ms: number
  total_tokens: number
  total_cost_usd: number
  cpst_usd: number
  radar_metrics: Record<string, number>
  model_leaderboard: {
    agent_version: string
    trace_count: number
    completion_rate: number
    pass_power_3: number
    avg_latency_ms: number
    avg_cost_usd: number
    status: string
  }[]
  active_alert_count: number
}

export interface TrendPoint {
  label: string
  trace_count: number
  avg_quality: number
  avg_latency_ms: number
  total_cost_usd: number
}

export interface ParetoPoint {
  name: string
  agent_version: string
  quality_score: number
  avg_cost_usd: number
  avg_latency_ms: number
  pass_power_k: number
  run_count: number
}

export interface FailureModeStat {
  mode: string
  label: string
  count: number
  percentage: number
}

// --- Agent Asset Hosting: System Prompts, Skills, MCP Servers ---

export interface PromptVersion {
  id: string
  prompt_id: string
  version: number
  content: string
  variables: string[]
  model_hint: string
  commit_message: string
  created_at: string
}

export interface PromptAsset {
  id: string
  project_id: string
  name: string
  slug: string
  description: string
  tags: string[]
  active_version: number
  latest_version: number
  active_content?: string
  variables?: string[]
  versions?: PromptVersion[]
  created_at: string
  updated_at: string
}

export interface SkillAsset {
  id: string
  project_id: string
  name: string
  slug: string
  version: string
  description: string
  category: string
  tags: string[]
  skill_md: string
  resources: Record<string, string>
  required_tools: string[]
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface MCPToolDef {
  name: string
  description: string
  input_schema?: Record<string, any>
}

export interface MCPServer {
  id: string
  project_id: string
  name: string
  slug: string
  description: string
  version: string
  transport: 'streamable_http' | 'sse' | 'stdio' | string
  endpoint_url: string
  command: string
  args: string[]
  headers: Record<string, string>
  env: Record<string, string>
  tools: MCPToolDef[]
  enabled: boolean
  health_status: 'UNKNOWN' | 'HEALTHY' | 'UNREACHABLE' | string
  last_error?: string
  last_checked_at?: string
  created_at: string
  updated_at: string
}

export interface AgentRuntimeBundle {
  prompt?: PromptAsset
  skills: SkillAsset[]
  mcpServers: Record<string, any>
  generated_at: string
}

export interface DiagnosisEvidence {
  span_id: string
  span_name: string
  span_type: string
  finding: string
}

export interface DiagnosisAction {
  priority: 'P0' | 'P1' | 'P2' | string
  action: string
  owner?: string
}

export interface TraceDiagnosis {
  id: string
  project_id: string
  trace_id: string
  trace_name?: string
  trace_status?: string
  agent_version?: string
  severity: 'CRITICAL' | 'HIGH' | 'MEDIUM' | 'LOW' | string
  category: string
  category_label: string
  summary: string
  root_cause: string
  error_chain: string[]
  evidence: DiagnosisEvidence[]
  suggestions: DiagnosisAction[]
  log_digest: string
  analysis_source: 'LLM_ASSISTED' | 'RULE_ENGINE' | string
  model?: string
  status: 'OPEN' | 'RESOLVED' | 'IGNORED' | string
  note?: string
  created_at: string
  updated_at: string
}

export interface SessionSummary {
  session_id: string
  project_id: string
  user_id?: string
  agent_version: string
  status: string
  turn_count: number
  error_count: number
  loop_count: number
  first_input: string
  last_input: string
  last_output: string
  total_latency_ms: number
  avg_latency_ms: number
  input_tokens: number
  output_tokens: number
  total_tokens: number
  total_cost_usd: number
  span_count: number
  tool_call_count: number
  avg_task_score?: number | null
  started_at: string
  ended_at: string
  duration_ms: number
  trace_ids: string[]
}

export interface SessionDetail {
  summary: SessionSummary
  turns: Trace[]
  tool_usage: Record<string, number>
  diagnosis_count: number
}
