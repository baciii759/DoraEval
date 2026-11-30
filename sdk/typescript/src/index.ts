import { redact, errorInfo } from './diagnostics.ts'
export { redact, errorInfo } from './diagnostics.ts'
export interface DoraEvalConfig {
  baseUrl: string
  projectId?: string
  serviceName?: string
  agentVersion?: string
  transport?: 'otlp' | 'batch'
  cacheTtlMs?: number
  headers?: Record<string, string>
}

export interface HostedPrompt {
  id: string
  name: string
  slug: string
  active_version: number
  variables: string[]
  content: string
  updated_at?: string
}

export interface HostedSkill {
  id: string
  name: string
  slug: string
  version: string
  description: string
  category: string
  skill_md: string
  resources: Record<string, string>
  required_tools: string[]
  enabled: boolean
}

export interface RuntimeBundle {
  prompt?: HostedPrompt & { active_content?: string }
  skills: HostedSkill[]
  mcpServers: Record<string, any>
  generated_at: string
}

export interface SpanInput {
  id?: string
  parent_observation_id?: string
  type: 'AGENT' | 'PLAN' | 'LLM' | 'TOOL' | 'RETRIEVER' | 'GUARDRAIL'
  name: string
  model?: string
  provider?: string
  input?: unknown
  output?: unknown
  status?: 'OK' | 'ERROR'
  status_message?: string
  latency_ms?: number
  input_tokens?: number
  output_tokens?: number
  cost_usd?: number
  attributes?: Record<string, unknown>
}

function toText(v: unknown): string {
  if (v === undefined || v === null) return ''
  return typeof v === 'string' ? v : JSON.stringify(v)
}

function uid(prefix: string): string {
  return `${prefix}_${Math.random().toString(36).slice(2, 12)}`
}

export class DoraEvalClient {
  private baseUrl: string
  private projectId: string
  private serviceName: string
  private agentVersion: string
  private transport: 'otlp' | 'batch'
  private cacheTtlMs: number
  private headers: Record<string, string>
  private cache = new Map<string, { exp: number; val: unknown }>()

  constructor(cfg: DoraEvalConfig) {
    this.baseUrl = cfg.baseUrl.replace(/\/+$/, '')
    this.projectId = cfg.projectId || 'proj_default'
    this.serviceName = cfg.serviceName || 'ts-agent'
    this.agentVersion = cfg.agentVersion || 'v1.0'
    this.transport = cfg.transport || 'batch'
    this.cacheTtlMs = cfg.cacheTtlMs ?? 60_000
    this.headers = cfg.headers || {}
  }

  private url(path: string, params?: Record<string, string>): string {
    const sp = new URLSearchParams({ project_id: this.projectId, ...(params || {}) })
    return `${this.baseUrl}${path}?${sp.toString()}`
  }

  private async getJson<T>(path: string, params?: Record<string, string>, cacheKey?: string): Promise<T> {
    if (cacheKey && this.cacheTtlMs > 0) {
      const hit = this.cache.get(cacheKey)
      if (hit && Date.now() < hit.exp) return hit.val as T
    }
    const res = await fetch(this.url(path, params), { headers: this.headers })
    if (!res.ok) throw new Error(`DoraEval HTTP ${res.status}: ${await res.text()}`)
    const data = (await res.json()) as T
    if (cacheKey && this.cacheTtlMs > 0) {
      this.cache.set(cacheKey, { exp: Date.now() + this.cacheTtlMs, val: data })
    }
    return data
  }

  // --- Resource Hosting ---

  getPrompt(slug: string, variables?: Record<string, string>): Promise<HostedPrompt> {
    const params: Record<string, string> = {}
    for (const [k, v] of Object.entries(variables || {})) params[`var_${k}`] = v
    return this.getJson<HostedPrompt>(
      `/api/v1/prompts/by-slug/${encodeURIComponent(slug)}`,
      params,
      `prompt:${slug}:${JSON.stringify(params)}`,
    )
  }

  getSkill(slug: string): Promise<HostedSkill> {
    return this.getJson<HostedSkill>(`/api/v1/skills/by-slug/${encodeURIComponent(slug)}`, undefined, `skill:${slug}`)
  }

  async getSkillRaw(slug: string): Promise<string> {
    const res = await fetch(this.url(`/api/v1/skills/by-slug/${encodeURIComponent(slug)}/raw`), { headers: this.headers })
    if (!res.ok) throw new Error(`DoraEval HTTP ${res.status}`)
    return res.text()
  }

  exportMCPConfig(slugs?: string[]): Promise<{ mcpServers: Record<string, any> }> {
    return this.getJson(`/api/v1/mcp-servers/export-config`, slugs?.length ? { slugs: slugs.join(',') } : undefined)
  }

  loadBundle(opts: { promptSlug?: string; skillSlugs?: string[]; mcpSlugs?: string[] }): Promise<RuntimeBundle> {
    const params: Record<string, string> = {}
    if (opts.promptSlug) params.prompt_slug = opts.promptSlug
    if (opts.skillSlugs?.length) params.skill_slugs = opts.skillSlugs.join(',')
    if (opts.mcpSlugs?.length) params.mcp_slugs = opts.mcpSlugs.join(',')
    return this.getJson<RuntimeBundle>('/api/v1/registry/bundle', params, `bundle:${JSON.stringify(params)}`)
  }

  getTrace(id: string): Promise<Record<string, unknown>> { return this.getJson(`/api/v1/traces/${encodeURIComponent(id)}`) }
  getTraceLogs(id: string): Promise<{ trace: Record<string, unknown>; entries: SpanInput[] }> { return this.getJson(`/api/v1/traces/${encodeURIComponent(id)}/logs`) }
  listTraces(params?: { session_id?: string; turn_id?: string; status?: string; limit?: string; offset?: string }): Promise<{ items: Record<string, unknown>[]; total: number }> { return this.getJson('/api/v1/traces', params) }

  // --- Trace Uploading ---

  startTrace(name: string, input: unknown, opts?: { sessionId?: string; userId?: string; agentVersion?: string; tags?: string[]; metadata?: Record<string, unknown> }) {
    const traceId = uid('tr')
    const rootId = uid('sp')
    const startedAt = Date.now()
    const spans: SpanInput[] = []
    const client = this

    return {
      traceId,
      addSpan(span: SpanInput) {
        spans.push({
          id: span.id || uid('sp'),
          parent_observation_id: span.parent_observation_id || rootId,
          ...span,
          input: toText(redact(span.input)),
          output: toText(redact(span.output)),
          attributes: redact(span.attributes),
          status_message: span.status_message ? redact(span.status_message) : undefined,
        })
      },
      async recordTool<T>(toolName: string, args: unknown, fn: () => Promise<T>): Promise<T> {
        const t0 = Date.now()
        try {
          const out = await fn()
          this.addSpan({ type: 'TOOL', name: toolName, input: args, output: out, status: 'OK', latency_ms: Date.now() - t0 })
          return out
        } catch (err: any) {
          this.addSpan({ type: 'TOOL', name: toolName, input: args, status: 'ERROR', status_message: String(err), attributes: { 'doraeval.error': errorInfo(err) }, latency_ms: Date.now() - t0 })
          throw err
        }
      },
      async flush(output: unknown, status: 'OK' | 'ERROR' = 'OK', error?: unknown) {
        const totalMs = Date.now() - startedAt
        const root: SpanInput = {
          id: rootId,
          type: 'AGENT',
          name,
          input: toText(input),
          output: toText(output),
          status,
          attributes: error ? { 'doraeval.error': errorInfo(error) } : undefined,
          latency_ms: totalMs,
        }
        const res = await fetch(client.url('/api/v1/ingest/batch'), {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', ...client.headers },
          body: JSON.stringify(redact({
            traces: [
              {
                id: traceId,
                name,
                agent_version: opts?.agentVersion || client.agentVersion,
                session_id: opts?.sessionId || '',
                user_id: opts?.userId || '',
                input: toText(input),
                output: toText(output),
                status,
                tags: opts?.tags || [],
                metadata: opts?.metadata || {},
                started_at: new Date(startedAt).toISOString(),
                ended_at: new Date().toISOString(),
                total_latency_ms: totalMs,
                observations: [root, ...spans],
              },
            ],
          })),
        })
        if (!res.ok) throw new Error(`DoraEval trace upload failed: ${res.status}`)
        return res.json()
      },
    }
  }
}
