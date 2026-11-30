package doraeval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Diagnostic payloads contain application data, never authentication headers.
// Redact also runs at upload time so direct attribute assignments are covered.
var bearerSecret = regexp.MustCompile(`(?i)\bBearer\s+[^\s"'<>]+`)
var assignedSecret = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|client[_-]?secret|authorization|cookie)["']?\s*[=:]\s*["']?)[^\s,"';&<>]+`)
var secretKey = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{12,}\b`)
var urlSecret = regexp.MustCompile(`(?i)([?&](?:token|api_key|key|password|secret|access_token)=)[^&#\s"']+`)

func RedactText(value string) string {
	value = bearerSecret.ReplaceAllString(value, "Bearer [REDACTED]")
	value = assignedSecret.ReplaceAllString(value, "${1}[REDACTED]")
	value = secretKey.ReplaceAllString(value, "[REDACTED]")
	return urlSecret.ReplaceAllString(value, "${1}[REDACTED]")
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(key))
	switch key {
	case "xapikey", "xgoogapikey", "xauthtoken", "deepseekkey", "openaikey", "anthropickey", "awsaccesskeyid", "awssecretaccesskey", "secretaccesskey", "accesskeyid", "sessiontoken", "authorization", "proxyauthorization", "cookie", "setcookie", "password", "passwd", "apikey", "token", "accesstoken", "refreshtoken", "clientsecret", "secret", "signingkey":
		return true
	}
	return false
}

func Redact(value any) any {
	// JSON normalization copies caller-owned maps and handles structs consistently.
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("[unserializable %T]", value)
	}
	var normalized any
	if json.Unmarshal(encoded, &normalized) != nil {
		return nil
	}
	var walk func(any) any
	walk = func(v any) any {
		switch item := v.(type) {
		case string:
			return RedactText(item)
		case map[string]any:
			for key, child := range item {
				if sensitiveKey(key) {
					item[key] = "[REDACTED]"
				} else {
					item[key] = walk(child)
				}
			}
		case []any:
			for index, child := range item {
				item[index] = walk(child)
			}
		}
		return v
	}
	return walk(normalized)
}

type ErrorInfo struct {
	Type       string   `json:"type"`
	Message    string   `json:"message"`
	Stacktrace string   `json:"stacktrace,omitempty"`
	Causes     []string `json:"causes,omitempty"`
	Details    any      `json:"details,omitempty"`
}

type DiagnosticError interface{ Diagnostics() any }

type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("doraeval HTTP %d: %s", e.Status, e.Body) }
func (c *Client) sendTrace(ctx context.Context, path string, payload any) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		_, last = c.doRequest(ctx, http.MethodPost, path, nil, payload)
		if last == nil {
			return nil
		}
		var response *HTTPError
		if errors.As(last, &response) && response.Status < 500 && response.Status != 429 {
			return last
		}
		if attempt == 2 {
			return last
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 150 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return last
}

func (s *Span) ensureAttributes() {
	if s.Attributes == nil {
		s.Attributes = map[string]any{}
	}
}
func (s *Span) SetRequest(value any) {
	s.ensureAttributes()
	s.Attributes["doraeval.call.request"] = Redact(value)
}
func (s *Span) SetResponse(value any) {
	s.ensureAttributes()
	s.Attributes["doraeval.call.response"] = Redact(value)
}
func (s *Span) AddEvent(name string, attributes any) {
	s.ensureAttributes()
	events, _ := s.Attributes["doraeval.events"].([]any)
	s.Attributes["doraeval.events"] = append(events, map[string]any{"name": name, "time": time.Now().UTC(), "attributes": Redact(attributes)})
}
func (s *Span) RecordError(err error) {
	if err == nil {
		return
	}
	s.ensureAttributes()
	info := ErrorInfo{Type: reflect.TypeOf(err).String(), Message: RedactText(err.Error()), Stacktrace: RedactText(string(debug.Stack()))}
	for cause, count := errors.Unwrap(err), 0; cause != nil && count < 16; cause, count = errors.Unwrap(cause), count+1 {
		info.Causes = append(info.Causes, RedactText(cause.Error()))
	}
	var details DiagnosticError
	if errors.As(err, &details) {
		info.Details = Redact(details.Diagnostics())
	}
	if previous, ok := s.Attributes["doraeval.error"].(ErrorInfo); ok && info.Details == nil {
		info.Details = previous.Details
	}
	s.Attributes["doraeval.error"] = info
	s.Status = "ERROR"
	s.StatusMessage = info.Message
}

func (t *Trace) StartChildSpan(parentID string, kind SpanType, name, input string) *Span {
	span := t.StartSpan(kind, name, input)
	if parentID != "" {
		span.ParentObservationID = parentID
	}
	return span
}

type Observation struct {
	ID                  string         `json:"id"`
	TraceID             string         `json:"trace_id"`
	ParentObservationID string         `json:"parent_observation_id"`
	Type                string         `json:"type"`
	Name                string         `json:"name"`
	Model               string         `json:"model"`
	Provider            string         `json:"provider"`
	Input               string         `json:"input"`
	Output              string         `json:"output"`
	Attributes          map[string]any `json:"attributes"`
	Status              string         `json:"status"`
	StatusMessage       string         `json:"status_message"`
	LatencyMS           int64          `json:"latency_ms"`
	InputTokens         int            `json:"input_tokens"`
	OutputTokens        int            `json:"output_tokens"`
	StartTime           time.Time      `json:"start_time"`
	EndTime             time.Time      `json:"end_time"`
}
type TraceData struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"project_id"`
	SessionID      string         `json:"session_id"`
	Name           string         `json:"name"`
	Status         string         `json:"status"`
	Input          string         `json:"input"`
	Output         string         `json:"output"`
	Metadata       map[string]any `json:"metadata"`
	Observations   []Observation  `json:"observations"`
	StartedAt      time.Time      `json:"started_at"`
	TotalLatencyMS int64          `json:"total_latency_ms"`
}
type TraceQuery struct {
	SessionID, TurnID, Status, Search string
	Limit, Offset                     int
}
type TracePage struct {
	Items []TraceData `json:"items"`
	Total int         `json:"total"`
}
type TraceLogs struct {
	Trace   TraceData     `json:"trace"`
	Entries []Observation `json:"entries"`
}

func (c *Client) GetTrace(ctx context.Context, id string) (*TraceData, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/api/v1/traces/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return nil, err
	}
	var result TraceData
	if err = json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
func (c *Client) GetTraceLogs(ctx context.Context, id string) (*TraceLogs, error) {
	data, err := c.doRequest(ctx, http.MethodGet, "/api/v1/traces/"+url.PathEscape(id)+"/logs", nil, nil)
	if err != nil {
		return nil, err
	}
	var result TraceLogs
	if err = json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
func (c *Client) ListTraces(ctx context.Context, query TraceQuery) (*TracePage, error) {
	params := url.Values{}
	for key, value := range map[string]string{"session_id": query.SessionID, "turn_id": query.TurnID, "status": query.Status, "search": query.Search} {
		if value != "" {
			params.Set(key, value)
		}
	}
	if query.Limit > 0 {
		params.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.Offset > 0 {
		params.Set("offset", strconv.Itoa(query.Offset))
	}
	data, err := c.doRequest(ctx, http.MethodGet, "/api/v1/traces", params, nil)
	if err != nil {
		return nil, err
	}
	var result TracePage
	if err = json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
