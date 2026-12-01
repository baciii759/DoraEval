package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agenteval-platform/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type probeHTTP struct {
	endpoint *url.URL
	headers  map[string]string
}

func (p probeHTTP) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != p.endpoint.Scheme || !strings.EqualFold(r.URL.Host, p.endpoint.Host) {
		return nil, errors.New("MCP 探活不能向其他站点发送请求")
	}
	req := r.Clone(r.Context())
	for k, v := range p.headers {
		req.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(req)
}

func probeTools(ctx context.Context, asset *domain.MCPServer) ([]domain.MCPToolDef, error) {
	u, err := url.Parse(asset.EndpointURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, errors.New("请检查 MCP 服务地址")
	}
	client := &http.Client{Transport: probeHTTP{u, asset.Headers}, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var transport mcp.Transport
	switch asset.Transport {
	case "streamable_http":
		transport = &mcp.StreamableClientTransport{Endpoint: asset.EndpointURL, HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: 1, MaxEventSize: 4 << 20}
	case "sse":
		transport = &mcp.SSEClientTransport{Endpoint: asset.EndpointURL, HTTPClient: client}
	default:
		return nil, errors.New("不支持此传输方式")
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "DoraEval probe", Version: "1"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		return nil, errors.New("MCP 初始化失败，请检查地址、授权和服务状态")
	}
	defer session.Close()
	tools := []domain.MCPToolDef{}
	var size int
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, errors.New("服务未能返回有效的工具目录")
		}
		if tool.Name == "" {
			return nil, errors.New("服务返回了缺少名称的工具")
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return nil, errors.New("工具定义无效")
		}
		size += len(schema) + len(tool.Name) + len(tool.Description)
		if len(tools) >= 1000 || size > 2<<20 {
			return nil, errors.New("工具目录超过探活大小限制")
		}
		var input map[string]any
		if err = json.Unmarshal(schema, &input); err != nil {
			return nil, errors.New("工具参数定义无效")
		}
		tools = append(tools, domain.MCPToolDef{Name: tool.Name, Description: tool.Description, InputSchema: input})
	}
	return tools, nil
}

func (s *Server) handlePingMCPServer(c *gin.Context) {
	m, err := s.repo.GetMCPServer(c.Request.Context(), c.Param("id"))
	if err != nil || m.ProjectID != s.projectID(c) {
		c.JSON(404, gin.H{"error": "MCP 服务不存在"})
		return
	}
	previous := m.UpdatedAt
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	m.LastError = ""
	m.HealthStatus = "HEALTHY"
	if m.Transport == "stdio" {
		if strings.TrimSpace(m.Command) == "" {
			err = errors.New("stdio 命令为空")
		}
	} else {
		var tools []domain.MCPToolDef
		tools, err = probeTools(ctx, m)
		if err == nil {
			m.Tools = tools
		}
	}
	if err != nil {
		m.HealthStatus = "UNREACHABLE"
		m.LastError = err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			m.LastError = "MCP 服务在 12 秒内未完成探活"
		}
	}
	now := time.Now().UTC()
	m.LastCheckedAt = &now
	m.UpdatedAt = now
	ok, err := s.repo.SaveMCPProbe(c.Request.Context(), m, previous)
	if err != nil {
		c.JSON(500, gin.H{"error": "探活结果保存失败"})
		return
	}
	if !ok {
		c.JSON(409, gin.H{"error": "服务配置已更新，请重新探活"})
		return
	}
	c.JSON(200, m)
}
