import axios from 'axios'
import type {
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
  OnlineEvalRule,
  OverviewMetrics,
  ParetoPoint,
  Score,
  Trace,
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
  getTraceGraph: (id: string) => http.get<TraceGraph>(`/traces/${id}/graph`).then((r) => r.data),
  promoteTrace: (id: string, payload: { target: 'dataset' | 'annotation_queue'; dataset_id?: string; queue_id?: string; expected_output?: string }) =>
    http.post(`/traces/${id}/promote`, payload).then((r) => r.data),
  sendDemoOTLP: (payload: any) => axios.post(`${pathPrefix}/v1/traces`, payload).then((r) => r.data),

  // Datasets
  listDatasets: () => http.get<{ items: Dataset[] }>('/datasets').then((r) => r.data.items),
  createDataset: (payload: Partial<Dataset>) => http.post<Dataset>('/datasets', payload).then((r) => r.data),
  deleteDataset: (id: string) => http.delete(`/datasets/${id}`).then((r) => r.data),
  listDatasetItems: (id: string) => http.get<{ items: DatasetItem[] }>(`/datasets/${id}/items`).then((r) => r.data.items),
  createDatasetItem: (id: string, payload: Partial<DatasetItem>) =>
    http.post<DatasetItem>(`/datasets/${id}/items`, payload).then((r) => r.data),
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
}
