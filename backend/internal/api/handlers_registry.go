package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var (
	promptVarRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.\-]+)\s*\}\}`)
	slugCleanRe = regexp.MustCompile(`[^a-z0-9\-_]+`)
)

func normalizeSlug(raw, fallback string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugCleanRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return fallback
	}
	return s
}

func extractPromptVars(content string) []string {
	matches := promptVarRe.FindAllStringSubmatch(content, -1)
	seen := map[string]bool{}
	vars := []string{}
	for _, m := range matches {
		if len(m) > 1 && !seen[m[1]] {
			seen[m[1]] = true
			vars = append(vars, m[1])
		}
	}
	return vars
}

func renderPromptContent(content string, values map[string]string) string {
	if len(values) == 0 {
		return content
	}
	return promptVarRe.ReplaceAllStringFunc(content, func(m string) string {
		sub := promptVarRe.FindStringSubmatch(m)
		if len(sub) > 1 {
			if val, ok := values[sub[1]]; ok {
				return val
			}
		}
		return m
	})
}

// ==================== 1. Hosted System Prompts ====================

func (s *Server) handleListPrompts(c *gin.Context) {
	list, err := s.repo.ListPrompts(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.PromptAsset{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreatePrompt(c *gin.Context) {
	var req struct {
		Name          string   `json:"name"`
		Slug          string   `json:"slug"`
		Description   string   `json:"description"`
		Tags          []string `json:"tags"`
		Content       string   `json:"content"`
		ModelHint     string   `json:"model_hint"`
		CommitMessage string   `json:"commit_message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and content are required"})
		return
	}
	now := time.Now().UTC()
	pid := "prm_" + uuid.NewString()[:8]
	slug := normalizeSlug(req.Slug, normalizeSlug(req.Name, pid))
	vars := extractPromptVars(req.Content)
	commitMsg := req.CommitMessage
	if commitMsg == "" {
		commitMsg = "initial version"
	}
	p := &domain.PromptAsset{
		ID: pid, ProjectID: s.projectID(c), Name: req.Name, Slug: slug,
		Description: req.Description, Tags: req.Tags, ActiveVersion: 1, LatestVersion: 1,
		ActiveContent: req.Content, Variables: vars, CreatedAt: now, UpdatedAt: now,
	}
	ver := &domain.PromptVersion{
		ID: "pv_" + uuid.NewString()[:8], PromptID: pid, Version: 1,
		Content: req.Content, Variables: vars, ModelHint: req.ModelHint,
		CommitMessage: commitMsg, CreatedAt: now,
	}
	if err := s.repo.CreatePrompt(c.Request.Context(), p, ver); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p.Versions = []domain.PromptVersion{*ver}
	c.JSON(http.StatusCreated, p)
}

func (s *Server) handleGetPrompt(c *gin.Context) {
	p, err := s.repo.GetPrompt(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "prompt not found"})
		return
	}
	c.JSON(http.StatusOK, p)
}

func (s *Server) handleGetPromptBySlug(c *gin.Context) {
	p, err := s.repo.GetPromptBySlug(c.Request.Context(), s.projectID(c), c.Param("slug"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "prompt slug not found"})
		return
	}
	// Optional query variable substitution: ?var_role=assistant
	vars := map[string]string{}
	for k, vals := range c.Request.URL.Query() {
		if strings.HasPrefix(k, "var_") && len(vals) > 0 {
			vars[strings.TrimPrefix(k, "var_")] = vals[0]
		}
	}
	rendered := renderPromptContent(p.ActiveContent, vars)
	c.JSON(http.StatusOK, gin.H{
		"id":             p.ID,
		"name":           p.Name,
		"slug":           p.Slug,
		"active_version": p.ActiveVersion,
		"variables":      p.Variables,
		"content":        rendered,
		"updated_at":     p.UpdatedAt,
	})
}

func (s *Server) handleCreatePromptVersion(c *gin.Context) {
	p, err := s.repo.GetPrompt(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "prompt not found"})
		return
	}
	var req struct {
		Content       string `json:"content"`
		ModelHint     string `json:"model_hint"`
		CommitMessage string `json:"commit_message"`
		Activate      bool   `json:"activate"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content is required"})
		return
	}
	now := time.Now().UTC()
	nextVer := p.LatestVersion + 1
	ver := &domain.PromptVersion{
		ID: "pv_" + uuid.NewString()[:8], PromptID: p.ID, Version: nextVer,
		Content: req.Content, Variables: extractPromptVars(req.Content),
		ModelHint: req.ModelHint, CommitMessage: req.CommitMessage, CreatedAt: now,
	}
	if err := s.repo.CreatePromptVersion(c.Request.Context(), ver); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	p.LatestVersion = nextVer
	if req.Activate {
		p.ActiveVersion = nextVer
	}
	p.UpdatedAt = now
	_ = s.repo.UpdatePrompt(c.Request.Context(), p)
	updated, _ := s.repo.GetPrompt(c.Request.Context(), p.ID)
	c.JSON(http.StatusCreated, updated)
}

func (s *Server) handleActivatePromptVersion(c *gin.Context) {
	p, err := s.repo.GetPrompt(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "prompt not found"})
		return
	}
	var req struct {
		Version int `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Version <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid version number required"})
		return
	}
	p.ActiveVersion = req.Version
	p.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdatePrompt(c.Request.Context(), p); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	updated, _ := s.repo.GetPrompt(c.Request.Context(), p.ID)
	c.JSON(http.StatusOK, updated)
}

func (s *Server) handleRenderPrompt(c *gin.Context) {
	p, err := s.repo.GetPrompt(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "prompt not found"})
		return
	}
	var req struct {
		Variables map[string]string `json:"variables"`
		Version   int               `json:"version"`
	}
	_ = c.ShouldBindJSON(&req)
	content := p.ActiveContent
	if req.Version > 0 {
		for _, v := range p.Versions {
			if v.Version == req.Version {
				content = v.Content
				break
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"prompt_id": p.ID,
		"slug":      p.Slug,
		"rendered":  renderPromptContent(content, req.Variables),
	})
}

func (s *Server) handleDeletePrompt(c *gin.Context) {
	if err := s.repo.DeletePrompt(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// ==================== 2. Hosted Skills (SKILL.md) ====================

func (s *Server) handleListSkills(c *gin.Context) {
	list, err := s.repo.ListSkills(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.SkillAsset{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateSkill(c *gin.Context) {
	var sk domain.SkillAsset
	if err := c.ShouldBindJSON(&sk); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(sk.Name) == "" || strings.TrimSpace(sk.SkillMD) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and skill_md are required"})
		return
	}
	now := time.Now().UTC()
	if sk.ID == "" {
		sk.ID = "sk_" + uuid.NewString()[:8]
	}
	sk.ProjectID = s.projectID(c)
	sk.Slug = normalizeSlug(sk.Slug, normalizeSlug(sk.Name, sk.ID))
	if sk.Version == "" {
		sk.Version = "1.0.0"
	}
	if sk.Category == "" {
		sk.Category = "general"
	}
	sk.Enabled = true
	sk.CreatedAt = now
	sk.UpdatedAt = now
	if err := s.repo.SaveSkill(c.Request.Context(), &sk); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, sk)
}

func (s *Server) handleUpdateSkill(c *gin.Context) {
	existing, err := s.repo.GetSkill(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "skill not found"})
		return
	}
	var sk domain.SkillAsset
	if err := c.ShouldBindJSON(&sk); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	sk.ID = existing.ID
	sk.ProjectID = existing.ProjectID
	sk.Slug = normalizeSlug(sk.Slug, existing.Slug)
	sk.CreatedAt = existing.CreatedAt
	sk.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveSkill(c.Request.Context(), &sk); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sk)
}

func (s *Server) handleGetSkillBySlug(c *gin.Context) {
	sk, err := s.repo.GetSkillBySlug(c.Request.Context(), s.projectID(c), c.Param("slug"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "skill not found"})
		return
	}
	c.JSON(http.StatusOK, sk)
}

func (s *Server) handleGetSkillRawMD(c *gin.Context) {
	sk, err := s.repo.GetSkillBySlug(c.Request.Context(), s.projectID(c), c.Param("slug"))
	if err != nil {
		c.String(http.StatusNotFound, "skill not found")
		return
	}
	body := sk.SkillMD
	if !strings.HasPrefix(strings.TrimSpace(body), "---") {
		body = fmt.Sprintf("---\nname: %s\ndescription: %s\nversion: %s\n---\n\n%s",
			sk.Slug, strings.ReplaceAll(sk.Description, "\n", " "), sk.Version, sk.SkillMD)
	}
	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.String(http.StatusOK, body)
}

func (s *Server) handleDeleteSkill(c *gin.Context) {
	if err := s.repo.DeleteSkill(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// ==================== 3. Hosted MCP Servers ====================

func (s *Server) handleListMCPServers(c *gin.Context) {
	list, err := s.repo.ListMCPServers(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if list == nil {
		list = []domain.MCPServer{}
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (s *Server) handleCreateMCPServer(c *gin.Context) {
	var m domain.MCPServer
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(m.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	now := time.Now().UTC()
	if m.ID == "" {
		m.ID = "mcp_" + uuid.NewString()[:8]
	}
	m.ProjectID = s.projectID(c)
	m.Slug = normalizeSlug(m.Slug, normalizeSlug(m.Name, m.ID))
	if m.Transport == "" {
		m.Transport = "streamable_http"
	}
	if m.Version == "" {
		m.Version = "1.0.0"
	}
	if m.HealthStatus == "" {
		m.HealthStatus = "UNKNOWN"
	}
	m.Enabled = true
	m.CreatedAt = now
	m.UpdatedAt = now
	if err := s.repo.SaveMCPServer(c.Request.Context(), &m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, m)
}

func (s *Server) handleUpdateMCPServer(c *gin.Context) {
	existing, err := s.repo.GetMCPServer(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "mcp server not found"})
		return
	}
	var m domain.MCPServer
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	m.ID = existing.ID
	m.ProjectID = existing.ProjectID
	m.Slug = normalizeSlug(m.Slug, existing.Slug)
	m.CreatedAt = existing.CreatedAt
	m.UpdatedAt = time.Now().UTC()
	if m.HealthStatus == "" {
		m.HealthStatus = existing.HealthStatus
	}
	if err := s.repo.SaveMCPServer(c.Request.Context(), &m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, m)
}

func (s *Server) handleDeleteMCPServer(c *gin.Context) {
	if err := s.repo.DeleteMCPServer(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// handlePingMCPServer performs a real connectivity / JSON-RPC tools/list probe against HTTP/SSE MCP endpoints.
func (s *Server) handlePingMCPServer(c *gin.Context) {
	m, err := s.repo.GetMCPServer(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "mcp server not found"})
		return
	}
	now := time.Now().UTC()
	m.LastCheckedAt = &now

	if m.Transport == "stdio" {
		if strings.TrimSpace(m.Command) != "" {
			m.HealthStatus = "HEALTHY"
			m.LastError = "stdio 配置完整（本地命令行传输，由客户端拉起）"
		} else {
			m.HealthStatus = "UNREACHABLE"
			m.LastError = "stdio command 不能为空"
		}
		_ = s.repo.SaveMCPServer(c.Request.Context(), m)
		c.JSON(http.StatusOK, m)
		return
	}

	if strings.TrimSpace(m.EndpointURL) == "" {
		m.HealthStatus = "UNREACHABLE"
		m.LastError = "endpoint_url 不能为空"
		_ = s.repo.SaveMCPServer(c.Request.Context(), m)
		c.JSON(http.StatusOK, m)
		return
	}

	// Send standard MCP JSON-RPC tools/list request
	rpcBody := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
		"params":  map[string]any{},
	}
	b, _ := json.Marshal(rpcBody)
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, m.EndpointURL, bytes.NewReader(b))
	if err != nil {
		m.HealthStatus = "UNREACHABLE"
		m.LastError = err.Error()
		_ = s.repo.SaveMCPServer(c.Request.Context(), m)
		c.JSON(http.StatusOK, m)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range m.Headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		m.HealthStatus = "UNREACHABLE"
		m.LastError = err.Error()
		_ = s.repo.SaveMCPServer(c.Request.Context(), m)
		c.JSON(http.StatusOK, m)
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode >= 400 {
		m.HealthStatus = "UNREACHABLE"
		m.LastError = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	} else {
		m.HealthStatus = "HEALTHY"
		m.LastError = ""
		// Auto-discover tools if JSON-RPC returned result.tools
		var rpcResp struct {
			Result struct {
				Tools []struct {
					Name        string         `json:"name"`
					Description string         `json:"description"`
					InputSchema map[string]any `json:"inputSchema"`
				} `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &rpcResp); err == nil && len(rpcResp.Result.Tools) > 0 {
			discovered := make([]domain.MCPToolDef, 0, len(rpcResp.Result.Tools))
			for _, t := range rpcResp.Result.Tools {
				discovered = append(discovered, domain.MCPToolDef{
					Name: t.Name, Description: t.Description, InputSchema: t.InputSchema,
				})
			}
			m.Tools = discovered
		}
	}
	m.UpdatedAt = now
	_ = s.repo.SaveMCPServer(c.Request.Context(), m)
	c.JSON(http.StatusOK, m)
}

func buildMCPClientEntry(m domain.MCPServer) map[string]any {
	if m.Transport == "stdio" {
		entry := map[string]any{
			"command": m.Command,
			"args":    m.Args,
		}
		if len(m.Env) > 0 {
			entry["env"] = m.Env
		}
		return entry
	}
	entry := map[string]any{
		"type": m.Transport,
		"url":  m.EndpointURL,
	}
	if len(m.Headers) > 0 {
		entry["headers"] = m.Headers
	}
	return entry
}

func (s *Server) handleExportMCPConfig(c *gin.Context) {
	list, err := s.repo.ListMCPServers(c.Request.Context(), s.projectID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	slugFilter := map[string]bool{}
	if raw := strings.TrimSpace(c.Query("slugs")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				slugFilter[p] = true
			}
		}
	}
	mcpMap := map[string]any{}
	for _, m := range list {
		if !m.Enabled {
			continue
		}
		if len(slugFilter) > 0 && !slugFilter[m.Slug] {
			continue
		}
		mcpMap[m.Slug] = buildMCPClientEntry(m)
	}
	c.JSON(http.StatusOK, gin.H{"mcpServers": mcpMap})
}

// ==================== 4. Combined Agent Runtime Bundle ====================

func (s *Server) handleRegistryBundle(c *gin.Context) {
	pid := s.projectID(c)
	bundle := domain.AgentRuntimeBundle{
		Skills:      []domain.SkillAsset{},
		MCPServers:  map[string]any{},
		GeneratedAt: time.Now().UTC(),
	}

	if ps := strings.TrimSpace(c.Query("prompt_slug")); ps != "" {
		if p, err := s.repo.GetPromptBySlug(c.Request.Context(), pid, ps); err == nil {
			bundle.Prompt = p
		}
	}
	if ss := strings.TrimSpace(c.Query("skill_slugs")); ss != "" {
		for _, sl := range strings.Split(ss, ",") {
			if sk, err := s.repo.GetSkillBySlug(c.Request.Context(), pid, strings.TrimSpace(sl)); err == nil && sk.Enabled {
				bundle.Skills = append(bundle.Skills, *sk)
			}
		}
	}
	if ms := strings.TrimSpace(c.Query("mcp_slugs")); ms != "" {
		for _, sl := range strings.Split(ms, ",") {
			if m, err := s.repo.GetMCPServerBySlug(c.Request.Context(), pid, strings.TrimSpace(sl)); err == nil && m.Enabled {
				bundle.MCPServers[m.Slug] = buildMCPClientEntry(*m)
			}
		}
	}
	c.JSON(http.StatusOK, bundle)
}
