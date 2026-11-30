package doraeval

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Transport string

const (
	TransportOTLP  Transport = "otlp"
	TransportBatch Transport = "batch"
)

type SpanType string

const (
	SpanAgent     SpanType = "AGENT"
	SpanPlan      SpanType = "PLAN"
	SpanLLM       SpanType = "LLM"
	SpanTool      SpanType = "TOOL"
	SpanRetriever SpanType = "RETRIEVER"
	SpanGuardrail SpanType = "GUARDRAIL"
)

type Options struct {
	BaseURL      string
	ProjectID    string
	ServiceName  string
	AgentVersion string
	Transport    Transport
	Timeout      time.Duration
	CacheTTL     time.Duration
	Headers      map[string]string
}

type Client struct {
	baseURL      string
	projectID    string
	serviceName  string
	agentVersion string
	transport    Transport
	cacheTTL     time.Duration
	headers      map[string]string
	httpClient   *http.Client

	mu    sync.RWMutex
	cache map[string]cacheItem
}

type cacheItem struct {
	expiresAt time.Time
	value     any
}

func NewClient(opts Options) *Client {
	base := opts.BaseURL
	if base == "" {
		base = os.Getenv("DORAEVAL_BASE_URL")
	}
	if base == "" {
		base = "http://localhost:8080"
	}
	if opts.ProjectID == "" {
		opts.ProjectID = "proj_default"
	}
	if opts.ServiceName == "" {
		opts.ServiceName = "go-agent"
	}
	if opts.AgentVersion == "" {
		opts.AgentVersion = "v1.0"
	}
	if opts.Transport == "" {
		opts.Transport = TransportOTLP
	}
	if opts.Timeout == 0 {
		opts.Timeout = 15 * time.Second
	}
	if opts.CacheTTL == 0 {
		opts.CacheTTL = 60 * time.Second
	}
	return &Client{
		baseURL:      strings.TrimRight(base, "/"),
		projectID:    opts.ProjectID,
		serviceName:  opts.ServiceName,
		agentVersion: opts.AgentVersion,
		transport:    opts.Transport,
		cacheTTL:     opts.CacheTTL,
		headers:      opts.Headers,
		httpClient:   &http.Client{Timeout: opts.Timeout},
		cache:        map[string]cacheItem{},
	}
}

// --- Hosted Asset Models ---

type HostedPrompt struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	ActiveVersion int      `json:"active_version"`
	Variables     []string `json:"variables"`
	Content       string   `json:"content"`
	ActiveContent string   `json:"active_content"`
	UpdatedAt     string   `json:"updated_at"`
}

type HostedSkill struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	Version       string            `json:"version"`
	Description   string            `json:"description"`
	Category      string            `json:"category"`
	SkillMD       string            `json:"skill_md"`
	Resources     map[string]string `json:"resources"`
	RequiredTools []string          `json:"required_tools"`
	Enabled       bool              `json:"enabled"`
}

type RuntimeBundle struct {
	Prompt      *HostedPrompt  `json:"prompt,omitempty"`
	Skills      []HostedSkill  `json:"skills"`
	MCPServers  map[string]any `json:"mcpServers"`
	GeneratedAt string         `json:"generated_at"`
}

type BundleRequest struct {
	PromptSlug string
	SkillSlugs []string
	MCPSlugs   []string
}

func (c *Client) buildURL(path string, params url.Values) string {
	if params == nil {
		params = url.Values{}
	}
	params.Set("project_id", c.projectID)
	return fmt.Sprintf("%s%s?%s", c.baseURL, path, params.Encode())
}

func (c *Client) doRequest(ctx context.Context, method, path string, params url.Values, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.buildURL(path, params), rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, &HTTPError{Status: resp.StatusCode, Body: RedactText(string(raw))}
	}
	return raw, nil
}

func (c *Client) cacheGet(key string) (any, bool) {
	if c.cacheTTL <= 0 {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	it, ok := c.cache[key]
	if ok && time.Now().Before(it.expiresAt) {
		return it.value, true
	}
	return nil, false
}

func (c *Client) cacheSet(key string, val any) {
	if c.cacheTTL <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache[key] = cacheItem{expiresAt: time.Now().Add(c.cacheTTL), value: val}
}

// GetPrompt fetches the active hosted System Prompt by slug, substituting {{variables}}.
func (c *Client) GetPrompt(ctx context.Context, slug string, vars map[string]string) (*HostedPrompt, error) {
	q := url.Values{}
	for k, v := range vars {
		q.Set("var_"+k, v)
	}
	cacheKey := "prompt:" + slug + ":" + q.Encode()
	if v, ok := c.cacheGet(cacheKey); ok {
		return v.(*HostedPrompt), nil
	}
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/v1/prompts/by-slug/"+url.PathEscape(slug), q, nil)
	if err != nil {
		return nil, err
	}
	var p HostedPrompt
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	c.cacheSet(cacheKey, &p)
	return &p, nil
}

// GetSkill fetches a hosted Skill object including SKILL.md and attached resources.
func (c *Client) GetSkill(ctx context.Context, slug string) (*HostedSkill, error) {
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/v1/skills/by-slug/"+url.PathEscape(slug), nil, nil)
	if err != nil {
		return nil, err
	}
	var sk HostedSkill
	if err := json.Unmarshal(raw, &sk); err != nil {
		return nil, err
	}
	return &sk, nil
}

// GetSkillRaw fetches standard SKILL.md text with YAML frontmatter.
func (c *Client) GetSkillRaw(ctx context.Context, slug string) (string, error) {
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/v1/skills/by-slug/"+url.PathEscape(slug)+"/raw", nil, nil)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// SyncSkillsToDir downloads hosted SKILL.md files and resources into targetDir/<slug>/.
func (c *Client) SyncSkillsToDir(ctx context.Context, slugs []string, targetDir string) ([]string, error) {
	var written []string
	for _, slug := range slugs {
		sk, err := c.GetSkill(ctx, slug)
		if err != nil {
			return written, err
		}
		rawMD, err := c.GetSkillRaw(ctx, slug)
		if err != nil {
			return written, err
		}
		dir := filepath.Join(targetDir, sk.Slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return written, err
		}
		mdFile := filepath.Join(dir, "SKILL.md")
		if err := os.WriteFile(mdFile, []byte(rawMD), 0o644); err != nil {
			return written, err
		}
		written = append(written, mdFile)
		for rel, content := range sk.Resources {
			clean := filepath.Clean(strings.TrimLeft(rel, `/\`))
			if strings.HasPrefix(clean, "..") {
				continue
			}
			outPath := filepath.Join(dir, clean)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
				return written, err
			}
			written = append(written, outPath)
		}
	}
	return written, nil
}

// ExportMCPConfig returns the standard {"mcpServers": {...}} configuration map.
func (c *Client) ExportMCPConfig(ctx context.Context, slugs []string) (map[string]any, error) {
	q := url.Values{}
	if len(slugs) > 0 {
		q.Set("slugs", strings.Join(slugs, ","))
	}
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/v1/mcp-servers/export-config", q, nil)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// LoadBundle fetches Prompt + Skills + MCPServers in one roundtrip.
func (c *Client) LoadBundle(ctx context.Context, req BundleRequest) (*RuntimeBundle, error) {
	q := url.Values{}
	if req.PromptSlug != "" {
		q.Set("prompt_slug", req.PromptSlug)
	}
	if len(req.SkillSlugs) > 0 {
		q.Set("skill_slugs", strings.Join(req.SkillSlugs, ","))
	}
	if len(req.MCPSlugs) > 0 {
		q.Set("mcp_slugs", strings.Join(req.MCPSlugs, ","))
	}
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/v1/registry/bundle", q, nil)
	if err != nil {
		return nil, err
	}
	var b RuntimeBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	if b.Prompt != nil && b.Prompt.Content == "" {
		b.Prompt.Content = b.Prompt.ActiveContent
	}
	return &b, nil
}

// --- Trace Builder & Uploader ---

type Span struct {
	ID                  string
	TraceID             string
	ParentObservationID string
	Type                SpanType
	Name                string
	Model               string
	Provider            string
	Input               string
	Output              string
	Attributes          map[string]any
	Status              string
	StatusMessage       string
	StartTime           time.Time
	EndTime             time.Time
	InputTokens         int
	OutputTokens        int
	CostUSD             float64
}

type Trace struct {
	client       *Client
	ID           string
	rootSpanID   string
	Name         string
	AgentVersion string
	SessionID    string
	UserID       string
	Input        string
	Output       string
	Status       string
	Attributes   map[string]any
	Tags         []string
	StartTime    time.Time
	spans        []*Span
	mu           sync.Mutex
}

func randomID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (c *Client) StartTrace(name, input string) *Trace {
	return &Trace{
		client:       c,
		ID:           randomID("tr"),
		rootSpanID:   randomID("sp"),
		Name:         name,
		AgentVersion: c.agentVersion,
		Input:        input,
		Status:       "OK",
		Attributes:   map[string]any{},
		StartTime:    time.Now().UTC(),
	}
}

func (t *Trace) StartSpan(kind SpanType, name, input string) *Span {
	sp := &Span{
		ID:                  randomID("sp"),
		TraceID:             t.ID,
		ParentObservationID: t.rootSpanID,
		Type:                kind,
		Name:                name,
		Input:               input,
		Status:              "OK",
		StartTime:           time.Now().UTC(),
		Attributes:          map[string]any{},
	}
	t.mu.Lock()
	t.spans = append(t.spans, sp)
	t.mu.Unlock()
	return sp
}

func (s *Span) End(output string, err error) {
	s.EndTime = time.Now().UTC()
	s.Output = output
	if err != nil {
		s.Status = "ERROR"
		s.RecordError(err)
	}
}

func (t *Trace) Flush(ctx context.Context, output string, err error) error {
	end := time.Now().UTC()
	t.Output = output
	if err != nil {
		t.Status = "ERROR"
	}
	root := &Span{
		ID:        t.rootSpanID,
		TraceID:   t.ID,
		Type:      SpanAgent,
		Name:      t.Name,
		Input:     t.Input,
		Output:    t.Output,
		Status:    t.Status,
		StartTime: t.StartTime,
		EndTime:   end,
		Attributes: map[string]any{
			"session.id": t.SessionID,
			"user.id":    t.UserID,
		},
	}
	if err != nil {
		root.RecordError(err)
	}
	for key, value := range t.Attributes {
		root.Attributes[key] = value
	}
	t.mu.Lock()
	allSpans := append([]*Span{root}, t.spans...)
	t.mu.Unlock()

	if t.client.transport == TransportBatch {
		return t.uploadBatch(ctx, allSpans)
	}
	return t.uploadOTLP(ctx, allSpans)
}

func otlpAttr(k string, v any) map[string]any {
	switch val := v.(type) {
	case int:
		return map[string]any{"key": k, "value": map[string]any{"intValue": fmt.Sprintf("%d", val)}}
	case bool:
		return map[string]any{"key": k, "value": map[string]any{"boolValue": val}}
	case float64:
		return map[string]any{"key": k, "value": map[string]any{"doubleValue": val}}
	case string:
		return map[string]any{"key": k, "value": map[string]any{"stringValue": RedactText(val)}}
	default:
		encoded, _ := json.Marshal(Redact(val))
		return map[string]any{"key": k, "value": map[string]any{"stringValue": string(encoded)}}
	}
}

func (t *Trace) uploadOTLP(ctx context.Context, spans []*Span) error {
	outSpans := make([]map[string]any, 0, len(spans))
	for _, sp := range spans {
		if sp.EndTime.IsZero() {
			sp.EndTime = time.Now().UTC()
		}
		kind := string(sp.Type)
		if sp.Type == SpanPlan {
			kind = "CHAIN"
		}
		attrs := []map[string]any{otlpAttr("openinference.span.kind", kind)}
		if sp.Type == SpanLLM {
			attrs = append(attrs, otlpAttr("gen_ai.operation.name", "chat"))
		} else if sp.Type == SpanTool {
			attrs = append(attrs, otlpAttr("gen_ai.operation.name", "execute_tool"), otlpAttr("gen_ai.tool.name", sp.Name))
		} else if sp.Type == SpanAgent {
			attrs = append(attrs, otlpAttr("gen_ai.operation.name", "invoke_agent"))
		}
		if sp.Model != "" {
			attrs = append(attrs, otlpAttr("gen_ai.request.model", sp.Model))
		}
		if sp.Provider != "" {
			attrs = append(attrs, otlpAttr("gen_ai.provider.name", sp.Provider))
		}
		if sp.Input != "" {
			attrs = append(attrs, otlpAttr("input.value", RedactText(sp.Input)))
		}
		if sp.Output != "" {
			attrs = append(attrs, otlpAttr("output.value", RedactText(sp.Output)))
		}
		if sp.InputTokens > 0 {
			attrs = append(attrs, otlpAttr("gen_ai.usage.input_tokens", sp.InputTokens))
		}
		if sp.OutputTokens > 0 {
			attrs = append(attrs, otlpAttr("gen_ai.usage.output_tokens", sp.OutputTokens))
		}
		for k, v := range Redact(sp.Attributes).(map[string]any) {
			if v != nil && fmt.Sprintf("%v", v) != "" {
				attrs = append(attrs, otlpAttr(k, v))
			}
		}
		code := 1
		if sp.Status == "ERROR" {
			code = 2
		}
		outSpans = append(outSpans, map[string]any{
			"traceId":           t.ID,
			"spanId":            sp.ID,
			"parentSpanId":      sp.ParentObservationID,
			"name":              sp.Name,
			"startTimeUnixNano": fmt.Sprintf("%d", sp.StartTime.UnixNano()),
			"endTimeUnixNano":   fmt.Sprintf("%d", sp.EndTime.UnixNano()),
			"status":            map[string]any{"code": code, "message": RedactText(sp.StatusMessage)},
			"attributes":        attrs,
		})
	}
	payload := map[string]any{
		"resourceSpans": []map[string]any{
			{
				"resource": map[string]any{
					"attributes": []map[string]any{
						otlpAttr("service.name", t.client.serviceName),
						otlpAttr("service.version", t.AgentVersion),
					},
				},
				"scopeSpans": []map[string]any{
					{"scope": map[string]any{"name": "doraeval-go-sdk"}, "spans": outSpans},
				},
			},
		},
	}
	return t.client.sendTrace(ctx, "/v1/traces", payload)
}

func (t *Trace) uploadBatch(ctx context.Context, spans []*Span) error {
	obs := make([]map[string]any, 0, len(spans))
	for _, sp := range spans {
		if sp.EndTime.IsZero() {
			sp.EndTime = time.Now().UTC()
		}
		obs = append(obs, map[string]any{
			"id":                    sp.ID,
			"parent_observation_id": sp.ParentObservationID,
			"type":                  string(sp.Type),
			"name":                  sp.Name,
			"model":                 sp.Model,
			"provider":              sp.Provider,
			"input":                 RedactText(sp.Input),
			"output":                RedactText(sp.Output),
			"status":                sp.Status,
			"status_message":        RedactText(sp.StatusMessage),
			"attributes":            Redact(sp.Attributes),
			"start_time":            sp.StartTime,
			"end_time":              sp.EndTime,
			"latency_ms":            sp.EndTime.Sub(sp.StartTime).Milliseconds(),
			"input_tokens":          sp.InputTokens,
			"output_tokens":         sp.OutputTokens,
			"cost_usd":              sp.CostUSD,
		})
	}
	payload := map[string]any{
		"traces": []map[string]any{
			{
				"id":               t.ID,
				"name":             t.Name,
				"agent_version":    t.AgentVersion,
				"session_id":       t.SessionID,
				"user_id":          t.UserID,
				"input":            RedactText(t.Input),
				"output":           RedactText(t.Output),
				"status":           t.Status,
				"tags":             t.Tags,
				"metadata":         Redact(t.Attributes),
				"started_at":       t.StartTime,
				"ended_at":         spans[0].EndTime,
				"total_latency_ms": spans[0].EndTime.Sub(t.StartTime).Milliseconds(),
				"observations":     obs,
			},
		},
	}
	return t.client.sendTrace(ctx, "/api/v1/ingest/batch", payload)
}
