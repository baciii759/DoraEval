import axios from 'axios'
import type {
  AgentRuntimeBundle,
  AgentTarget,
  AnnotationQueue,
  AnnotationTask,
  CalibrationReport,
  Dataset,
  DatasetItem,
  Evaluator,
  Experiment,
  ExperimentCompareResult,
  ExperimentRun,
  FailureModeStat,
  GateCheckResult,
  GateRule,
  JudgeSettings,
  MCPServer,
  OnlineEvalRule,
  OverviewMetrics,
  ParetoPoint,
  PromptAsset,
  Score,
  ScoreLogItem,
  SessionDetail,
  SessionSummary,
  SkillAsset,
  Trace,
  TraceDiagnosis,
  TraceGraph,
  TrendPoint,
} from './types'

const pathPrefix = window.location.pathname.startsWith('/doraeval')
  ? '/doraeval'
  : window.location.pathname.startsWith('/agenteval')
    ? '/agenteval'
    : ''

const http = axios.create({
  baseURL: `${pathPrefix}/api/v1`,
  timeout: 30000,
})

export const api = {
  // Analytics
  getOverview: () => http.get<OverviewMetrics>('/analytics/overview').then((r) => r.data),
  getTrends: () => http.get<{ items: TrendPoint[] }>('/analytics/trends').then((r) => r.data.items),
  getPareto: () => http.get<{ items: ParetoPoint[] }>('/analytics/pareto').then((r) => r.data.items),
  getFailureModes: () =>
    http.get<{ items: FailureModeStat[]; total_failures: number }>('/analytics/failure-modes').then((r) => r.data),

  // Traces
  listTraces: (params?: Record<string, any>) =>
    http.get<{ items: Trace[]; total: number }>('/traces', { params }).then((r) => r.data),
  getTrace: (id: string) => http.get<Trace>(`/traces/${id}`).then((r) => r.data),
  getTraceLogs: (id: string) => http.get<{ trace: Trace; entries: import('./types').Observation[] }>(`/traces/${id}/logs`).then(r => r.data),
  getTraceGraph: (id: string) => http.get<TraceGraph>(`/traces/${id}/graph`).then((r) => r.data),
  promoteTrace: (id: string, payload: { target: 'dataset' | 'annotation_queue'; dataset_id?: string; queue_id?: string; expected_output?: string }) =>
    http.post(`/traces/${id}/promote`, payload).then((r) => r.data),
  evaluateTrace: (id: string, payload?: { evaluator_ids?: string[]; expected_output?: string; expected_trajectory?: string[] }) =>
    http.post<{ trace_id: string; evaluated_count: number; judge_configured: boolean; scores: Score[] }>(`/traces/${id}/evaluate`, payload || {}, { timeout: 60000 }).then((r) => r.data),
  diagnoseTrace: (id: string, payload?: { mode?: 'auto' | 'rule_only'; extra_context?: string }) =>
    http.post<TraceDiagnosis>(`/traces/${id}/diagnose`, payload || {}, { timeout: 60000 }).then((r) => r.data),
  listTraceDiagnoses: (id: string) =>
    http.get<{ items: TraceDiagnosis[]; total: number }>(`/traces/${id}/diagnoses`).then((r) => r.data),
  listSessions: (params?: Record<string, any>) =>
    http.get<{ items: SessionSummary[]; total: number }>('/sessions', { params }).then((r) => r.data),
  getSession: (sessionId: string) =>
    http.get<SessionDetail>(`/sessions/${encodeURIComponent(sessionId)}`).then((r) => r.data),
  evaluateSession: (sessionId: string, payload?: { evaluator_ids?: string[] }) =>
    http
      .post<{
        session_id: string
        turn_count: number
        evaluated_scores: number
        passed_scores: number
        judge_configured: boolean
      }>(`/sessions/${encodeURIComponent(sessionId)}/evaluate`, payload || {}, { timeout: 180000 })
      .then((r) => r.data),
  listDiagnoses: (params?: Record<string, any>) =>
    http
      .get<{
        items: TraceDiagnosis[]
        total: number
        open_count: number
        resolved_count: number
        critical_count: number
        llm_count: number
      }>('/diagnoses', { params })
      .then((r) => r.data),
  updateDiagnosis: (id: string, payload: { status?: string; note?: string }) =>
    http.patch<TraceDiagnosis>(`/diagnoses/${id}`, payload).then((r) => r.data),
  deleteDiagnosis: (id: string) => http.delete<{ deleted: boolean; id: string }>(`/diagnoses/${id}`).then((r) => r.data),
  humanExportUrl: () => `${pathPrefix}/api/v1/scores/human-export`,
  sendDemoOTLP: (payload: any) => axios.post(`${pathPrefix}/v1/traces`, payload).then((r) => r.data),

  // Datasets
  listDatasets: () => http.get<{ items: Dataset[] }>('/datasets').then((r) => r.data.items),
  createDataset: (payload: Partial<Dataset>) => http.post<Dataset>('/datasets', payload).then((r) => r.data),
  deleteDataset: (id: string) => http.delete(`/datasets/${id}`).then((r) => r.data),
  listDatasetItems: (id: string) => http.get<{ items: DatasetItem[] }>(`/datasets/${id}/items`).then((r) => r.data.items),
  createDatasetItem: (id: string, payload: Partial<DatasetItem>) =>
    http.post<DatasetItem>(`/datasets/${id}/items`, payload).then((r) => r.data),
  updateDatasetItem: (dsId: string, itemId: string, payload: Partial<DatasetItem>) =>
    http.put<DatasetItem>(`/datasets/${dsId}/items/${itemId}`, payload).then((r) => r.data),
  deleteDatasetItem: (dsId: string, itemId: string) =>
    http.delete(`/datasets/${dsId}/items/${itemId}`).then((r) => r.data),
  importDatasetJSONL: (id: string, jsonl: string) =>
    http.post<{ imported_count: number }>(`/datasets/${id}/import`, { jsonl }).then((r) => r.data),

  // Evaluators
  listEvaluators: () => http.get<{ items: Evaluator[] }>('/evaluators').then((r) => r.data.items),
  createEvaluator: (payload: Partial<Evaluator>) => http.post<Evaluator>('/evaluators', payload).then((r) => r.data),
  updateEvaluator: (id: string, payload: Partial<Evaluator>) =>
    http.put<Evaluator>(`/evaluators/${id}`, payload).then((r) => r.data),
  deleteEvaluator: (id: string) => http.delete(`/evaluators/${id}`).then((r) => r.data),
  dryRunEvaluator: (id: string, payload: any) => http.post<Score>(`/evaluators/${id}/dry-run`, payload).then((r) => r.data),
  getCalibration: (id: string) => http.get<CalibrationReport>(`/evaluators/${id}/calibration`).then((r) => r.data),

  // Targets
  listTargets: () => http.get<{ items: AgentTarget[] }>('/targets').then((r) => r.data.items),
  createTarget: (payload: Partial<AgentTarget>) => http.post<AgentTarget>('/targets', payload).then((r) => r.data),
  updateTarget: (id: string, payload: Partial<AgentTarget>) =>
    http.put<AgentTarget>(`/targets/${id}`, payload).then((r) => r.data),
  deleteTarget: (id: string) => http.delete(`/targets/${id}`).then((r) => r.data),

  // Experiments
  listExperiments: () => http.get<{ items: Experiment[] }>('/experiments').then((r) => r.data.items),
  createExperiment: (payload: any) => http.post<Experiment>('/experiments', payload).then((r) => r.data),
  deleteExperiment: (id: string) => http.delete(`/experiments/${id}`).then((r) => r.data),
  runExperiment: (id: string) => http.post(`/experiments/${id}/run`).then((r) => r.data),
  listExperimentRuns: (id: string) => http.get<{ items: ExperimentRun[] }>(`/experiments/${id}/runs`).then((r) => r.data.items),
  experimentSnapshot: (id: string) => http.get<Record<string, unknown>>(`/experiments/${id}/snapshot`).then(r => r.data),
  compareExperiments: (baseId: string, candId: string) =>
    http.get<ExperimentCompareResult>(`/experiments/compare?ids=${encodeURIComponent(baseId)},${encodeURIComponent(candId)}`).then((r) => r.data),
  gateCheck: (id: string, rules?: GateRule[]) =>
    http.post<GateCheckResult>(`/experiments/${id}/gate-check`, { rules }).then((r) => r.data),
  streamExperiment: (id: string, onProgress: (evt: any) => void) => {
    const es = new EventSource(`${pathPrefix}/api/v1/experiments/${id}/stream`)
    es.addEventListener('progress', (e: MessageEvent) => {
      try {
        onProgress(JSON.parse(e.data))
      } catch {
        // ignore parse error
      }
    })
    return es
  },

  // Scores & Annotations
  listScores: (params?: Record<string, any>) =>
    http
      .get<{ items: ScoreLogItem[]; total: number; pass_count: number; fail_count: number; unknown_count?: number; error_count?: number; human_count: number }>('/scores', { params })
      .then((r) => r.data),
  createScore: (payload: Partial<Score>) => http.post<Score>('/scores', payload).then((r) => r.data),
  listAnnotationQueues: () => http.get<{ items: AnnotationQueue[] }>('/annotation-queues').then((r) => r.data.items),
  createAnnotationQueue: (payload: Partial<AnnotationQueue>) =>
    http.post<AnnotationQueue>('/annotation-queues', payload).then((r) => r.data),
  listAnnotationTasks: (queueId: string) =>
    http.get<{ items: AnnotationTask[] }>(`/annotation-queues/${queueId}/tasks`).then((r) => r.data.items),
  submitAnnotationTask: (taskId: string, payload: any) =>
    http.post<AnnotationTask>(`/annotation-tasks/${taskId}/submit`, payload).then((r) => r.data),

  // Online Rules
  listOnlineRules: () => http.get<{ items: OnlineEvalRule[] }>('/online-rules').then((r) => r.data.items),
  createOnlineRule: (payload: Partial<OnlineEvalRule>) => http.post<OnlineEvalRule>('/online-rules', payload).then((r) => r.data),
  updateOnlineRule: (id: string, payload: Partial<OnlineEvalRule>) =>
    http.put<OnlineEvalRule>(`/online-rules/${id}`, payload).then((r) => r.data),
  deleteOnlineRule: (id: string) => http.delete(`/online-rules/${id}`).then((r) => r.data),

  // Settings
  getJudgeSettings: () => http.get<JudgeSettings>('/settings/judge').then((r) => r.data),
  updateJudgeSettings: (payload: Partial<JudgeSettings>) =>
    http.put<JudgeSettings>('/settings/judge', payload).then((r) => r.data),

  // Hosted System Prompts
  listPrompts: () => http.get<{ items: PromptAsset[] }>('/prompts').then((r) => r.data.items),
  createPrompt: (payload: any) => http.post<PromptAsset>('/prompts', payload).then((r) => r.data),
  deletePrompt: (id: string) => http.delete(`/prompts/${id}`).then((r) => r.data),
  createPromptVersion: (id: string, payload: any) =>
    http.post<PromptAsset>(`/prompts/${id}/versions`, payload).then((r) => r.data),
  activatePromptVersion: (id: string, version: number) =>
    http.post<PromptAsset>(`/prompts/${id}/activate`, { version }).then((r) => r.data),
  renderPrompt: (id: string, variables: Record<string, string>, version?: number) =>
    http.post<{ rendered: string }>(`/prompts/${id}/render`, { variables, version }).then((r) => r.data),

  // Hosted Skills (SKILL.md)
  listSkills: () => http.get<{ items: SkillAsset[] }>('/skills').then((r) => r.data.items),
  createSkill: (payload: Partial<SkillAsset>) => http.post<SkillAsset>('/skills', payload).then((r) => r.data),
  updateSkill: (id: string, payload: Partial<SkillAsset>) =>
    http.put<SkillAsset>(`/skills/${id}`, payload).then((r) => r.data),
  deleteSkill: (id: string) => http.delete(`/skills/${id}`).then((r) => r.data),

  // Hosted MCP Servers
  listMCPServers: () => http.get<{ items: MCPServer[] }>('/mcp-servers').then((r) => r.data.items),
  createMCPServer: (payload: Partial<MCPServer>) => http.post<MCPServer>('/mcp-servers', payload).then((r) => r.data),
  updateMCPServer: (id: string, payload: Partial<MCPServer>) =>
    http.put<MCPServer>(`/mcp-servers/${id}`, payload).then((r) => r.data),
  deleteMCPServer: (id: string) => http.delete(`/mcp-servers/${id}`).then((r) => r.data),
  pingMCPServer: (id: string) => http.post<MCPServer>(`/mcp-servers/${id}/ping`).then((r) => r.data),
  exportMCPConfig: (slugs?: string[]) =>
    http
      .get<{ mcpServers: Record<string, any> }>('/mcp-servers/export-config', {
        params: slugs?.length ? { slugs: slugs.join(',') } : undefined,
      })
      .then((r) => r.data),

  // Runtime Bundle
  getRegistryBundle: (params: { prompt_slug?: string; skill_slugs?: string; mcp_slugs?: string }) =>
    http.get<AgentRuntimeBundle>('/registry/bundle', { params }).then((r) => r.data),
  apiBaseUrl: () => `${window.location.origin}${pathPrefix}/api/v1`,
}
