package domain

import "time"

type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Trace struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"project_id"`
	SessionID      string         `json:"session_id"`
	UserID         string         `json:"user_id"`
	Name           string         `json:"name"`
	Status         string         `json:"status"` // OK | ERROR
	Input          string         `json:"input"`
	Output         string         `json:"output"`
	Metadata       map[string]any `json:"metadata"`
	Tags           []string       `json:"tags"`
	TotalLatencyMs int64          `json:"total_latency_ms"`
	TTFTMs         int64          `json:"ttft_ms"`
	InputTokens    int            `json:"input_tokens"`
	OutputTokens   int            `json:"output_tokens"`
	TotalTokens    int            `json:"total_tokens"`
	TotalCostUSD   float64        `json:"total_cost_usd"`
	SpanCount      int            `json:"span_count"`
	ToolCallCount  int            `json:"tool_call_count"`
	HasLoop        bool           `json:"has_loop"`
	AgentVersion   string         `json:"agent_version"`
	Release        string         `json:"release"`
	StartedAt      time.Time      `json:"started_at"`
	EndedAt        time.Time      `json:"ended_at"`
	Observations   []Observation  `json:"observations,omitempty"`
	Scores         []Score        `json:"scores,omitempty"`
}

type Observation struct {
	ID                  string         `json:"id"`
	TraceID             string         `json:"trace_id"`
	ParentObservationID string         `json:"parent_observation_id"`
	ProjectID           string         `json:"project_id"`
	Type                string         `json:"type"` // AGENT | PLAN | LLM | TOOL | RETRIEVER | GUARDRAIL | EVENT
	Name                string         `json:"name"`
	Model               string         `json:"model"`
	Provider            string         `json:"provider"`
	Input               string         `json:"input"`
	Output              string         `json:"output"`
	Attributes          map[string]any `json:"attributes"`
	Status              string         `json:"status"` // OK | ERROR
	StatusMessage       string         `json:"status_message"`
	StartTime           time.Time      `json:"start_time"`
	EndTime             time.Time      `json:"end_time"`
	LatencyMs           int64          `json:"latency_ms"`
	TTFTMs              int64          `json:"ttft_ms"`
	InputTokens         int            `json:"input_tokens"`
	OutputTokens        int            `json:"output_tokens"`
	CachedTokens        int            `json:"cached_tokens"`
	ReasoningTokens     int            `json:"reasoning_tokens"`
	CostUSD             float64        `json:"cost_usd"`
	Children            []*Observation `json:"children,omitempty"`
}

type Score struct {
	Outcome          string    `json:"outcome,omitempty"`
	EvaluatorVersion string    `json:"evaluator_version,omitempty"`
	ID               string    `json:"id"`
	ProjectID        string    `json:"project_id"`
	TraceID          string    `json:"trace_id"`
	ObservationID    string    `json:"observation_id,omitempty"`
	ExperimentID     string    `json:"experiment_id,omitempty"`
	ExperimentRunID  string    `json:"experiment_run_id,omitempty"`
	EvaluatorID      string    `json:"evaluator_id,omitempty"`
	Name             string    `json:"name"`
	DataType         string    `json:"data_type"` // NUMERIC | BOOLEAN | CATEGORICAL
	ValueNumeric     float64   `json:"value_numeric"`
	ValueString      string    `json:"value_string,omitempty"`
	Passed           bool      `json:"passed"`
	Reasoning        string    `json:"reasoning,omitempty"`
	Source           string    `json:"source"` // AUTO_RULE | TRAJECTORY | LLM_JUDGE | HUMAN | ONLINE
	Author           string    `json:"author,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type Dataset struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Version     string    `json:"version"`
	Tags        []string  `json:"tags"`
	ItemCount   int       `json:"item_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DatasetItem struct {
	Spec               CaseSpec       `json:"spec,omitempty"`
	ID                 string         `json:"id"`
	DatasetID          string         `json:"dataset_id"`
	Input              string         `json:"input"`
	ExpectedOutput     string         `json:"expected_output"`
	ExpectedTrajectory []string       `json:"expected_trajectory"`
	Metadata           map[string]any `json:"metadata"`
	SourceTraceID      string         `json:"source_trace_id,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
}

type Evaluator struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"project_id"`
	Name          string         `json:"name"`
	MetricKey     string         `json:"metric_key"`
	Category      string         `json:"category"` // L1_OUTCOME | L2_TRAJECTORY | L3_TOOL | L4_RAG | L5_SAFETY | L6_OPS
	Type          string         `json:"type"`     // DETERMINISTIC | TRAJECTORY | LLM_JUDGE | WEBHOOK
	Description   string         `json:"description"`
	Config        map[string]any `json:"config"`
	PassThreshold float64        `json:"pass_threshold"`
	Enabled       bool           `json:"enabled"`
	CreatedAt     time.Time      `json:"created_at"`
}

type AgentTarget struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"project_id"`
	Name          string         `json:"name"`
	Type          string         `json:"type"` // BUILTIN_MOCK | OPENAI_COMPATIBLE | HTTP_WEBHOOK
	EndpointURL   string         `json:"endpoint_url"`
	Model         string         `json:"model"`
	PromptVersion string         `json:"prompt_version"`
	SystemPrompt  string         `json:"system_prompt"`
	Config        map[string]any `json:"config"`
	CreatedAt     time.Time      `json:"created_at"`
}

type ExperimentSummary struct {
	CompleteGroups    int                `json:"complete_groups"`
	LatencySamples    int                `json:"latency_samples"`
	CostSamples       int                `json:"cost_samples"`
	ValidRuns         int                `json:"valid_runs"`
	UnknownRuns       int                `json:"unknown_runs"`
	ErrorRuns         int                `json:"error_runs"`
	Coverage          float64            `json:"coverage"`
	EffectivePassRate float64            `json:"effective_pass_rate"`
	MetricCounts      map[string]int     `json:"metric_counts,omitempty"`
	SkillReport       *SkillReport       `json:"skill_report,omitempty"`
	PassAt1           float64            `json:"pass_at_1"`
	PassAtK           float64            `json:"pass_at_k"`
	PassPowerK        float64            `json:"pass_power_k"`
	TrialsPerItem     int                `json:"trials_per_item"`
	AvgLatencyMs      float64            `json:"avg_latency_ms"`
	P95LatencyMs      float64            `json:"p95_latency_ms"`
	TotalTokens       int                `json:"total_tokens"`
	TotalCostUSD      float64            `json:"total_cost_usd"`
	CPSTUSD           float64            `json:"cpst_usd"`
	SuccessCount      int                `json:"success_count"`
	TotalItems        int                `json:"total_items"`
	MetricAverages    map[string]float64 `json:"metric_averages"`
	PassRates         map[string]float64 `json:"pass_rates"`
}

type Experiment struct {
	Snapshot      *ExperimentSnapshot `json:"-"`
	SnapshotHash  string              `json:"snapshot_hash,omitempty"`
	ID            string              `json:"id"`
	ProjectID     string              `json:"project_id"`
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	DatasetID     string              `json:"dataset_id"`
	DatasetName   string              `json:"dataset_name"`
	TargetID      string              `json:"target_id"`
	TargetName    string              `json:"target_name"`
	PromptVersion string              `json:"prompt_version"`
	EvaluatorIDs  []string            `json:"evaluator_ids"`
	TrialsPerItem int                 `json:"trials_per_item"`
	Concurrency   int                 `json:"concurrency"`
	Status        string              `json:"status"` // PENDING | RUNNING | COMPLETED | FAILED
	TotalRuns     int                 `json:"total_runs"`
	CompletedRuns int                 `json:"completed_runs"`
	Summary       ExperimentSummary   `json:"summary"`
	CreatedAt     time.Time           `json:"created_at"`
	CompletedAt   *time.Time          `json:"completed_at,omitempty"`
}

type ExperimentRun struct {
	Arm            string         `json:"arm,omitempty"`
	Evidence       *SkillEvidence `json:"skill_evidence,omitempty"`
	ID             string         `json:"id"`
	ExperimentID   string         `json:"experiment_id"`
	DatasetItemID  string         `json:"dataset_item_id"`
	TrialIndex     int            `json:"trial_index"`
	TraceID        string         `json:"trace_id"`
	Input          string         `json:"input"`
	ExpectedOutput string         `json:"expected_output"`
	ActualOutput   string         `json:"actual_output"`
	Status         string         `json:"status"`
	Passed         bool           `json:"passed"`
	LatencyMs      int64          `json:"latency_ms"`
	CostUSD        float64        `json:"cost_usd"`
	Tokens         int            `json:"tokens"`
	Scores         []Score        `json:"scores,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

type AnnotationQueue struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"project_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	RubricMetrics  []string  `json:"rubric_metrics"`
	PendingCount   int       `json:"pending_count"`
	CompletedCount int       `json:"completed_count"`
	CreatedAt      time.Time `json:"created_at"`
}

type AnnotationTask struct {
	ID                string             `json:"id"`
	QueueID           string             `json:"queue_id"`
	TraceID           string             `json:"trace_id"`
	Status            string             `json:"status"` // PENDING | COMPLETED | SKIPPED
	Assignee          string             `json:"assignee"`
	RubricScores      map[string]float64 `json:"rubric_scores"`
	Passed            bool               `json:"passed"`
	CorrectedOutput   string             `json:"corrected_output"`
	Notes             string             `json:"notes"`
	PromotedDatasetID string             `json:"promoted_dataset_id,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
	CompletedAt       *time.Time         `json:"completed_at,omitempty"`
	Trace             *Trace             `json:"trace,omitempty"`
}

type OnlineEvalRule struct {
	ID                 string     `json:"id"`
	ProjectID          string     `json:"project_id"`
	Name               string     `json:"name"`
	Enabled            bool       `json:"enabled"`
	SampleRate         float64    `json:"sample_rate"` // 0.0 ~ 1.0
	FilterAgentVersion string     `json:"filter_agent_version"`
	FilterStatus       string     `json:"filter_status"`
	EvaluatorIDs       []string   `json:"evaluator_ids"`
	AlertThreshold     float64    `json:"alert_threshold"`
	HitCount           int        `json:"hit_count"`
	AlertCount         int        `json:"alert_count"`
	LastTriggeredAt    *time.Time `json:"last_triggered_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type JudgeSettings struct {
	Provider       string `json:"provider"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	APIKey         string `json:"api_key,omitempty"`
	HasAPIKey      bool   `json:"has_api_key"`
	UseCoT         bool   `json:"use_cot"`
	UseEscapeHatch bool   `json:"use_escape_hatch"`
	PositionSwap   bool   `json:"position_swap"`
}

// --- Graph, Diff, Gate, Calibration, Analytics DTOs ---

type GraphNode struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	Tokens    int    `json:"tokens"`
	Model     string `json:"model,omitempty"`
	IsLoop    bool   `json:"is_loop"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
}

type GraphEdge struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	Label    string `json:"label,omitempty"`
	IsLoop   bool   `json:"is_loop"`
	Animated bool   `json:"animated"`
}

type TraceGraph struct {
	TraceID    string      `json:"trace_id"`
	HasLoop    bool        `json:"has_loop"`
	LoopDetail string      `json:"loop_detail,omitempty"`
	Nodes      []GraphNode `json:"nodes"`
	Edges      []GraphEdge `json:"edges"`
}

type MetricDelta struct {
	Metric    string  `json:"metric"`
	Baseline  float64 `json:"baseline"`
	Candidate float64 `json:"candidate"`
	Delta     float64 `json:"delta"`
	Status    string  `json:"status"` // IMPROVED | REGRESSED | UNCHANGED
}

type ItemDiff struct {
	DatasetItemID      string             `json:"dataset_item_id"`
	InputPreview       string             `json:"input_preview"`
	ExpectedOutput     string             `json:"expected_output"`
	DiffStatus         string             `json:"diff_status"` // IMPROVED | REGRESSED | UNCHANGED
	BaselinePassed     bool               `json:"baseline_passed"`
	CandidatePassed    bool               `json:"candidate_passed"`
	BaselineOutput     string             `json:"baseline_output"`
	CandidateOutput    string             `json:"candidate_output"`
	BaselineLatencyMs  int64              `json:"baseline_latency_ms"`
	CandidateLatencyMs int64              `json:"candidate_latency_ms"`
	BaselineCostUSD    float64            `json:"baseline_cost_usd"`
	CandidateCostUSD   float64            `json:"candidate_cost_usd"`
	BaselineScores     map[string]float64 `json:"baseline_scores"`
	CandidateScores    map[string]float64 `json:"candidate_scores"`
	BaselineTraceID    string             `json:"baseline_trace_id"`
	CandidateTraceID   string             `json:"candidate_trace_id"`
	BaselinePassRate   float64            `json:"baseline_pass_rate"`
	CandidatePassRate  float64            `json:"candidate_pass_rate"`
}

type ExperimentCompareResult struct {
	Baseline       Experiment    `json:"baseline"`
	Candidate      Experiment    `json:"candidate"`
	MetricDeltas   []MetricDelta `json:"metric_deltas"`
	ImprovedCount  int           `json:"improved_count"`
	RegressedCount int           `json:"regressed_count"`
	UnchangedCount int           `json:"unchanged_count"`
	ItemDiffs      []ItemDiff    `json:"item_diffs"`
}

type GateRule struct {
	Metric   string  `json:"metric"`   // e.g. "pass_power_k", "task_completion", "avg_latency_ms", "cpst_usd"
	Operator string  `json:"operator"` // ">=" | "<=" | ">" | "<"
	Value    float64 `json:"value"`
}

type GateRuleResult struct {
	Reason string   `json:"reason,omitempty"`
	Rule   GateRule `json:"rule"`
	Actual *float64 `json:"actual"`
	Passed bool     `json:"passed"`
}

type GateCheckResult struct {
	ExperimentID string           `json:"experiment_id"`
	Passed       bool             `json:"passed"`
	Summary      string           `json:"summary"`
	Results      []GateRuleResult `json:"results"`
}

type ConfusionMatrix struct {
	TruePositive  int `json:"true_positive"`  // Human Pass & Judge Pass
	TrueNegative  int `json:"true_negative"`  // Human Fail & Judge Fail
	FalsePositive int `json:"false_positive"` // Human Fail & Judge Pass
	FalseNegative int `json:"false_negative"` // Human Pass & Judge Fail
}

type DisagreementCase struct {
	TraceID     string  `json:"trace_id"`
	TraceName   string  `json:"trace_name"`
	HumanPassed bool    `json:"human_passed"`
	JudgePassed bool    `json:"judge_passed"`
	HumanScore  float64 `json:"human_score"`
	JudgeScore  float64 `json:"judge_score"`
	JudgeReason string  `json:"judge_reason"`
	HumanNotes  string  `json:"human_notes"`
}

type CalibrationReport struct {
	EvaluatorID   string             `json:"evaluator_id"`
	EvaluatorName string             `json:"evaluator_name"`
	MetricKey     string             `json:"metric_key"`
	SampleCount   int                `json:"sample_count"`
	AgreementRate float64            `json:"agreement_rate"`
	CohensKappa   float64            `json:"cohens_kappa"`
	Status        string             `json:"status"` // CALIBRATED | NEEDS_TUNING | INSUFFICIENT_DATA
	Matrix        ConfusionMatrix    `json:"matrix"`
	Disagreements []DisagreementCase `json:"disagreements"`
}

type OverviewMetrics struct {
	TotalTraces       int                `json:"total_traces"`
	ErrorTraces       int                `json:"error_traces"`
	LoopTraces        int                `json:"loop_traces"`
	AvgTaskCompletion float64            `json:"avg_task_completion"`
	LatestPassPowerK  float64            `json:"latest_pass_power_k"`
	P50LatencyMs      float64            `json:"p50_latency_ms"`
	P95LatencyMs      float64            `json:"p95_latency_ms"`
	TotalTokens       int                `json:"total_tokens"`
	TotalCostUSD      float64            `json:"total_cost_usd"`
	CPSTUSD           float64            `json:"cpst_usd"`
	RadarMetrics      map[string]float64 `json:"radar_metrics"`
	ModelLeaderboard  []LeaderboardRow   `json:"model_leaderboard"`
	ActiveAlertCount  int                `json:"active_alert_count"`
}

type LeaderboardRow struct {
	AgentVersion   string  `json:"agent_version"`
	TraceCount     int     `json:"trace_count"`
	CompletionRate float64 `json:"completion_rate"`
	PassPower3     float64 `json:"pass_power_3"`
	AvgLatencyMs   float64 `json:"avg_latency_ms"`
	AvgCostUSD     float64 `json:"avg_cost_usd"`
	Status         string  `json:"status"` // HEALTHY | ALERT
}

type TrendPoint struct {
	Label        string  `json:"label"`
	TraceCount   int     `json:"trace_count"`
	AvgQuality   float64 `json:"avg_quality"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	TotalCostUSD float64 `json:"total_cost_usd"`
}

type ParetoPoint struct {
	Name         string  `json:"name"`
	AgentVersion string  `json:"agent_version"`
	QualityScore float64 `json:"quality_score"`
	AvgCostUSD   float64 `json:"avg_cost_usd"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	PassPowerK   float64 `json:"pass_power_k"`
	RunCount     int     `json:"run_count"`
}

type FailureModeStat struct {
	Mode       string  `json:"mode"`
	Label      string  `json:"label"`
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}

type TraceFilter struct {
	SessionID    string
	TurnID       string
	ProjectID    string
	Search       string
	Status       string
	AgentVersion string
	HasLoop      *bool
	ToolName     string
	Limit        int
	Offset       int
}

// --- Agent Asset Hosting: System Prompts, Skills (SKILL.md), MCP Servers ---

type PromptAsset struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	Name          string          `json:"name"`
	Slug          string          `json:"slug"`
	Description   string          `json:"description"`
	Tags          []string        `json:"tags"`
	ActiveVersion int             `json:"active_version"`
	LatestVersion int             `json:"latest_version"`
	ActiveContent string          `json:"active_content,omitempty"`
	Variables     []string        `json:"variables,omitempty"`
	Versions      []PromptVersion `json:"versions,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type PromptVersion struct {
	ID            string    `json:"id"`
	PromptID      string    `json:"prompt_id"`
	Version       int       `json:"version"`
	Content       string    `json:"content"`
	Variables     []string  `json:"variables"`
	ModelHint     string    `json:"model_hint"`
	CommitMessage string    `json:"commit_message"`
	CreatedAt     time.Time `json:"created_at"`
}

type SkillAsset struct {
	ID            string            `json:"id"`
	ProjectID     string            `json:"project_id"`
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	Version       string            `json:"version"`
	Description   string            `json:"description"`
	Category      string            `json:"category"`
	Tags          []string          `json:"tags"`
	SkillMD       string            `json:"skill_md"`
	Resources     map[string]string `json:"resources"` // e.g. {"scripts/run.py": "..."}
	RequiredTools []string          `json:"required_tools"`
	Enabled       bool              `json:"enabled"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type MCPToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema,omitempty"`
}

type MCPServer struct {
	ID            string            `json:"id"`
	ProjectID     string            `json:"project_id"`
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	Description   string            `json:"description"`
	Version       string            `json:"version"`
	Transport     string            `json:"transport"` // streamable_http | sse | stdio
	EndpointURL   string            `json:"endpoint_url"`
	Command       string            `json:"command"`
	Args          []string          `json:"args"`
	Headers       map[string]string `json:"headers"`
	Env           map[string]string `json:"env"`
	Tools         []MCPToolDef      `json:"tools"`
	Enabled       bool              `json:"enabled"`
	HealthStatus  string            `json:"health_status"` // UNKNOWN | HEALTHY | UNREACHABLE
	LastError     string            `json:"last_error,omitempty"`
	LastCheckedAt *time.Time        `json:"last_checked_at,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type AgentRuntimeBundle struct {
	Prompt      *PromptAsset   `json:"prompt,omitempty"`
	Skills      []SkillAsset   `json:"skills"`
	MCPServers  map[string]any `json:"mcpServers"`
	GeneratedAt time.Time      `json:"generated_at"`
}

// --- Error Trace Diagnosis ---

type DiagnosisEvidence struct {
	SpanID   string `json:"span_id"`
	SpanName string `json:"span_name"`
	SpanType string `json:"span_type"`
	Finding  string `json:"finding"`
}

type DiagnosisAction struct {
	Priority string `json:"priority"` // P0 | P1 | P2
	Action   string `json:"action"`
	Owner    string `json:"owner,omitempty"`
}

type TraceDiagnosis struct {
	ID             string              `json:"id"`
	ProjectID      string              `json:"project_id"`
	TraceID        string              `json:"trace_id"`
	TraceName      string              `json:"trace_name,omitempty"`
	TraceStatus    string              `json:"trace_status,omitempty"`
	AgentVersion   string              `json:"agent_version,omitempty"`
	Severity       string              `json:"severity"`       // CRITICAL | HIGH | MEDIUM | LOW
	Category       string              `json:"category"`       // NETWORK_GATEWAY | UPSTREAM_LLM_ERROR | RATE_LIMIT | TIMEOUT | TOOL_FAILURE | CONTEXT_OVERFLOW | LOOP_STUCK | AUTH_CONFIG | AGENT_LOGIC | UNKNOWN
	CategoryLabel  string              `json:"category_label"` // Human-readable Chinese label
	Summary        string              `json:"summary"`
	RootCause      string              `json:"root_cause"`
	ErrorChain     []string            `json:"error_chain"`
	Evidence       []DiagnosisEvidence `json:"evidence"`
	Suggestions    []DiagnosisAction   `json:"suggestions"`
	LogDigest      string              `json:"log_digest"`
	AnalysisSource string              `json:"analysis_source"` // LLM_ASSISTED | RULE_ENGINE
	Model          string              `json:"model,omitempty"`
	Status         string              `json:"status"` // OPEN | RESOLVED | IGNORED
	Note           string              `json:"note,omitempty"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

type DiagnosisFilter struct {
	ProjectID string
	TraceID   string
	Status    string
	Category  string
	Severity  string
	Search    string
	Limit     int
}

// --- Multi-Turn Session Aggregation ---

type SessionFilter struct {
	ProjectID    string
	Search       string
	Status       string // OK | ERROR
	AgentVersion string
	HasLoop      *bool
	MinTurns     int
	Limit        int
	Offset       int
}

type SessionSummary struct {
	SessionID      string    `json:"session_id"`
	ProjectID      string    `json:"project_id"`
	UserID         string    `json:"user_id,omitempty"`
	AgentVersion   string    `json:"agent_version"`
	Status         string    `json:"status"` // OK | ERROR
	TurnCount      int       `json:"turn_count"`
	ErrorCount     int       `json:"error_count"`
	LoopCount      int       `json:"loop_count"`
	FirstInput     string    `json:"first_input"`
	LastInput      string    `json:"last_input"`
	LastOutput     string    `json:"last_output"`
	TotalLatencyMs int64     `json:"total_latency_ms"`
	AvgLatencyMs   int64     `json:"avg_latency_ms"`
	InputTokens    int       `json:"input_tokens"`
	OutputTokens   int       `json:"output_tokens"`
	TotalTokens    int       `json:"total_tokens"`
	TotalCostUSD   float64   `json:"total_cost_usd"`
	SpanCount      int       `json:"span_count"`
	ToolCallCount  int       `json:"tool_call_count"`
	AvgTaskScore   *float64  `json:"avg_task_score,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	EndedAt        time.Time `json:"ended_at"`
	DurationMs     int64     `json:"duration_ms"`
	TraceIDs       []string  `json:"trace_ids"`
}

type SessionDetail struct {
	Summary        SessionSummary `json:"summary"`
	Turns          []Trace        `json:"turns"`
	ToolUsage      map[string]int `json:"tool_usage"`
	DiagnosisCount int            `json:"diagnosis_count"`
}
