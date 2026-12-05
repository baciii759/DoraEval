package domain

import (
	"context"
	"time"
)

// Repository abstracts dual-mode persistence (Local SQLite vs Enterprise PostgreSQL + ClickHouse).
type Repository interface {
	Close() error

	// Projects
	EnsureDefaultProject(ctx context.Context) (*Project, error)
	ListProjects(ctx context.Context) ([]Project, error)

	// Traces & Observations (OLAP Layer in Enterprise Mode)
	SaveTrace(ctx context.Context, trace *Trace) error
	SaveObservations(ctx context.Context, obs []Observation) error
	ListTraces(ctx context.Context, filter TraceFilter) ([]Trace, int, error)
	GetTrace(ctx context.Context, id string) (*Trace, error)
	ListObservationsByTrace(ctx context.Context, traceID string) ([]Observation, error)
	ListSessions(ctx context.Context, filter SessionFilter) ([]SessionSummary, int, error)
	GetSession(ctx context.Context, projectID, sessionID string) (*SessionDetail, error)

	// Scores (OLAP Layer in Enterprise Mode)
	SaveScore(ctx context.Context, score *Score) error
	ListScoresByTrace(ctx context.Context, traceID string) ([]Score, error)
	ListScoresByExperiment(ctx context.Context, experimentID string) ([]Score, error)
	ListAllScores(ctx context.Context, projectID string) ([]Score, error)

	// Datasets
	CreateDataset(ctx context.Context, ds *Dataset) error
	ListDatasets(ctx context.Context, projectID string) ([]Dataset, error)
	GetDataset(ctx context.Context, id string) (*Dataset, error)
	DeleteDataset(ctx context.Context, id string) error
	CreateDatasetItem(ctx context.Context, item *DatasetItem) error
	ListDatasetItems(ctx context.Context, datasetID string) ([]DatasetItem, error)
	DeleteDatasetItem(ctx context.Context, id string) error

	// Evaluators
	CreateEvaluator(ctx context.Context, ev *Evaluator) error
	UpdateEvaluator(ctx context.Context, ev *Evaluator) error
	ListEvaluators(ctx context.Context, projectID string) ([]Evaluator, error)
	GetEvaluator(ctx context.Context, id string) (*Evaluator, error)
	DeleteEvaluator(ctx context.Context, id string) error

	// Agent Targets
	CreateTarget(ctx context.Context, target *AgentTarget) error
	UpdateTarget(ctx context.Context, target *AgentTarget) error
	ListTargets(ctx context.Context, projectID string) ([]AgentTarget, error)
	GetTarget(ctx context.Context, id string) (*AgentTarget, error)
	DeleteTarget(ctx context.Context, id string) error

	// Experiments
	CreateExperiment(ctx context.Context, exp *Experiment) error
	ClaimExperiment(ctx context.Context, id string) (bool, error)
	UpdateExperiment(ctx context.Context, exp *Experiment) error
	ListExperiments(ctx context.Context, projectID string) ([]Experiment, error)
	GetExperiment(ctx context.Context, id string) (*Experiment, error)
	DeleteExperiment(ctx context.Context, id string) error
	SaveExperimentRun(ctx context.Context, run *ExperimentRun) error
	ListExperimentRuns(ctx context.Context, experimentID string) ([]ExperimentRun, error)

	// Annotation Queues & Tasks
	CreateAnnotationQueue(ctx context.Context, q *AnnotationQueue) error
	ListAnnotationQueues(ctx context.Context, projectID string) ([]AnnotationQueue, error)
	GetAnnotationQueue(ctx context.Context, id string) (*AnnotationQueue, error)
	CreateAnnotationTask(ctx context.Context, task *AnnotationTask) error
	UpdateAnnotationTask(ctx context.Context, task *AnnotationTask) error
	ListAnnotationTasks(ctx context.Context, queueID string) ([]AnnotationTask, error)
	GetAnnotationTask(ctx context.Context, id string) (*AnnotationTask, error)

	// Online Eval Rules
	CreateOnlineRule(ctx context.Context, rule *OnlineEvalRule) error
	UpdateOnlineRule(ctx context.Context, rule *OnlineEvalRule) error
	ListOnlineRules(ctx context.Context, projectID string) ([]OnlineEvalRule, error)
	GetOnlineRule(ctx context.Context, id string) (*OnlineEvalRule, error)
	DeleteOnlineRule(ctx context.Context, id string) error

	// Settings
	GetJudgeSettings(ctx context.Context) (*JudgeSettings, error)
	SaveJudgeSettings(ctx context.Context, settings *JudgeSettings) error

	// Hosted System Prompts
	CreatePrompt(ctx context.Context, p *PromptAsset, firstVer *PromptVersion) error
	UpdatePrompt(ctx context.Context, p *PromptAsset) error
	DeletePrompt(ctx context.Context, id string) error
	ListPrompts(ctx context.Context, projectID string) ([]PromptAsset, error)
	GetPrompt(ctx context.Context, id string) (*PromptAsset, error)
	GetPromptBySlug(ctx context.Context, projectID, slug string) (*PromptAsset, error)
	CreatePromptVersion(ctx context.Context, v *PromptVersion) error
	ListPromptVersions(ctx context.Context, promptID string) ([]PromptVersion, error)

	// Hosted Skills (SKILL.md)
	SaveSkill(ctx context.Context, sk *SkillAsset) error
	DeleteSkill(ctx context.Context, id string) error
	ListSkills(ctx context.Context, projectID string) ([]SkillAsset, error)
	GetSkill(ctx context.Context, id string) (*SkillAsset, error)
	GetSkillBySlug(ctx context.Context, projectID, slug string) (*SkillAsset, error)

	// Hosted MCP Servers
	SaveMCPServer(ctx context.Context, m *MCPServer) error
	SaveMCPProbe(ctx context.Context, m *MCPServer, previous time.Time) (bool, error)
	DeleteMCPServer(ctx context.Context, id string) error
	ListMCPServers(ctx context.Context, projectID string) ([]MCPServer, error)
	GetMCPServer(ctx context.Context, id string) (*MCPServer, error)
	GetMCPServerBySlug(ctx context.Context, projectID, slug string) (*MCPServer, error)

	// Trace Diagnoses
	SaveTraceDiagnosis(ctx context.Context, diag *TraceDiagnosis) error
	UpdateTraceDiagnosis(ctx context.Context, diag *TraceDiagnosis) error
	GetTraceDiagnosis(ctx context.Context, id string) (*TraceDiagnosis, error)
	ListTraceDiagnosesByTrace(ctx context.Context, traceID string) ([]TraceDiagnosis, error)
	ListTraceDiagnoses(ctx context.Context, filter DiagnosisFilter) ([]TraceDiagnosis, error)
	DeleteTraceDiagnosis(ctx context.Context, id string) error
}
