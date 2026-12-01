package evaluator

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"agenteval-platform/internal/domain"
)

func unscored(sc *domain.Score, outcome, reason string) {
	sc.Outcome, sc.ValueString, sc.ValueNumeric, sc.Passed, sc.Reasoning = outcome, outcome, 0, false, reason
}

func binaryScore(sc *domain.Score, pass bool, success, failure string) {
	sc.DataType = "BOOLEAN"
	sc.Passed, sc.ValueNumeric, sc.Reasoning = pass, 0, failure
	if pass {
		sc.ValueNumeric, sc.Reasoning = 1, success
	}
}

func evaluateBudget(mode string, in EvalInput, sc *domain.Score) {
	var measured bool
	var actual, limit int64
	unit := "Token"
	if mode == "token_budget" {
		if in.Spec.Budget.Tokens == nil {
			unscored(sc, "UNKNOWN", "该用例未配置 Token 预算")
			return
		}
		limit = int64(*in.Spec.Budget.Tokens)
		if in.Trace != nil {
			actual = int64(in.Trace.TotalTokens)
			measured, _ = in.Trace.Metadata["tokens_measured"].(bool)
		}
	} else {
		if in.Spec.Budget.DurationMS == nil {
			unscored(sc, "UNKNOWN", "该用例未配置耗时预算")
			return
		}
		limit = *in.Spec.Budget.DurationMS
		unit = "ms"
		if in.Trace != nil {
			actual = in.Trace.TotalLatencyMs
			measured, _ = in.Trace.Metadata["latency_measured"].(bool)
		}
	}
	if !measured || actual < 0 {
		unscored(sc, "UNKNOWN", "缺少完整的被测 Agent 用量："+unit)
		return
	}
	if limit < 0 {
		unscored(sc, "ERROR", "预算不能为负数")
		return
	}
	message := fmt.Sprintf("被测 Agent 合计 %d %s，用例上限 %d %s", actual, unit, limit, unit)
	binaryScore(sc, actual <= limit, message, message)
}

type matchState uint8

const (
	mismatch matchState = iota
	missing
	match
)

func observationObject(v any, raw string) (map[string]any, bool) {
	if v == nil {
		v = raw
	}
	if value, ok := v.(map[string]any); ok {
		return value, true
	}
	var obj map[string]any
	text, ok := v.(string)
	if !ok || json.Unmarshal([]byte(text), &obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// Object assertions compare named fields recursively. Arrays must match in order and length.
func mismatchField(want, got any, path string) string {
	if fields, ok := want.(map[string]any); ok {
		obj, ok := got.(map[string]any)
		if !ok {
			return path
		}
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v, exists := obj[k]
			if !exists {
				return path + "." + k
			}
			if bad := mismatchField(fields[k], v, path+"."+k); bad != "" {
				return bad
			}
		}
		return ""
	}
	if !reflect.DeepEqual(want, got) {
		return path
	}
	return ""
}

func callMatch(w domain.CallExpectation, o domain.Observation) (matchState, string) {
	if o.Name != w.Name {
		return mismatch, "工具名不匹配"
	}
	unknown := ""
	if w.Status != "" {
		if o.Status == "" || strings.EqualFold(o.Status, "UNKNOWN") {
			unknown = "缺少调用状态"
		} else if !strings.EqualFold(o.Status, w.Status) {
			return mismatch, "调用状态不匹配"
		}
	}
	if w.Turn > 0 {
		turn, err := strconv.Atoi(fmt.Sprint(o.Attributes["turn"]))
		if err != nil || turn < 1 {
			unknown = "缺少调用轮次"
		} else if turn != w.Turn {
			return mismatch, fmt.Sprintf("实际为第 %d 轮", turn)
		}
	}
	for _, part := range []struct {
		name, raw string
		expected  map[string]any
	}{{"arguments", o.Input, w.Arguments}, {"result", o.Output, w.Result}} {
		if part.expected == nil {
			continue
		}
		obj, ok := observationObject(o.Attributes[part.name], part.raw)
		if !ok {
			unknown = "缺少可核对的 " + part.name
			continue
		}
		if bad := mismatchField(part.expected, obj, part.name); bad != "" {
			return mismatch, bad + " 不匹配"
		}
	}
	if unknown != "" {
		return missing, unknown
	}
	return match, ""
}

// Each observed call is consumed at most once; augmenting paths allow overlapping
// assertions (e.g. lookup(any) followed by lookup(A)) to match unordered traces.
func firstUnmatched(edges [][]matchState, n int, ordered, strict, allowMissing bool) int {
	fits := func(w, a int) bool { x := edges[w][a]; return x == match || allowMissing && x == missing }
	if strict {
		for w := range edges {
			if w >= n || !fits(w, w) {
				return w
			}
		}
		return -1
	}
	if ordered {
		pos := 0
		for w := range edges {
			for pos < n && !fits(w, pos) {
				pos++
			}
			if pos == n {
				return w
			}
			pos++
		}
		return -1
	}
	assigned := make([]int, n)
	var augment func(int, []bool) bool
	augment = func(w int, seen []bool) bool {
		for a := 0; a < n; a++ {
			if seen[a] || !fits(w, a) {
				continue
			}
			seen[a] = true
			if assigned[a] == 0 || augment(assigned[a]-1, seen) {
				assigned[a] = w + 1
				return true
			}
		}
		return false
	}
	for w := range edges {
		if !augment(w, make([]bool, n)) {
			return w
		}
	}
	return -1
}

func evaluateCalls(mode string, in EvalInput, sc *domain.Score) {
	wants := in.Spec.Calls
	if len(wants) == 0 {
		for _, name := range in.ExpectedTrajectory {
			wants = append(wants, domain.CallExpectation{Name: name})
		}
	}
	if len(wants) == 0 {
		unscored(sc, "UNKNOWN", "用例未定义工具轨迹断言")
		return
	}
	var actual []domain.Observation
	for _, o := range in.Observations {
		if o.Type == "TOOL" {
			actual = append(actual, o)
		}
	}
	if in.Trace != nil && in.Trace.Metadata["tools_measured"] == false && len(actual) == 0 {
		unscored(sc, "UNKNOWN", "目标未报告工具轨迹")
		return
	}
	if mode == "strict" && len(actual) != len(wants) {
		binaryScore(sc, false, "", fmt.Sprintf("预期 %d 次工具调用，实际 %d 次", len(wants), len(actual)))
		return
	}
	edges := make([][]matchState, len(wants))
	reasons := make([]string, len(wants))
	for i, w := range wants {
		edges[i] = make([]matchState, len(actual))
		for j, o := range actual {
			state, why := callMatch(w, o)
			edges[i][j] = state
			if o.Name == w.Name && why != "" {
				reasons[i] = why
			}
		}
	}
	ordered := mode == "in_order" || in.Spec.Ordered
	i := firstUnmatched(edges, len(actual), ordered, mode == "strict", false)
	if i < 0 {
		binaryScore(sc, true, fmt.Sprintf("全部 %d 项工具断言已匹配", len(wants)), "")
		return
	}
	upper := firstUnmatched(edges, len(actual), ordered, mode == "strict", true)
	if upper >= 0 {
		i = upper
	}
	msg := fmt.Sprintf("第 %d 项工具断言 %s", i+1, wants[i].Name)
	if wants[i].Turn > 0 {
		msg += fmt.Sprintf("（第 %d 轮）", wants[i].Turn)
	}
	if upper < 0 {
		unscored(sc, "UNKNOWN", msg+" 缺少完整的轮次、状态或参数结果证据")
		return
	}
	why := reasons[i]
	if why == "" {
		why = "没有可一对一匹配的实际调用，请核对次数及顺序"
	}
	binaryScore(sc, false, "", msg+"："+why)
}

func evaluateSupplement(in EvalInput, sc *domain.Score) {
	gold := in.Spec.ExpectedChanges
	if len(gold) == 0 {
		unscored(sc, "UNKNOWN", "用例未设置期望主题与目标")
		return
	}
	var result struct {
		Changes []struct {
			Action                    string
			TargetID                  string `json:"targetId"`
			Title, Markdown, Fragment string
		}
	}
	if err := json.Unmarshal([]byte(in.ActualOutput), &result); err != nil || len(result.Changes) != len(gold) {
		binaryScore(sc, false, "", fmt.Sprintf("预期 %d 项独立的问题补充，实际返回 %d 项", len(gold), len(result.Changes)))
		return
	}
	edges := make([][]matchState, len(gold))
	for i, w := range gold {
		edges[i] = make([]matchState, len(result.Changes))
		for j, c := range result.Changes {
			text := c.Markdown
			if text == "" {
				text = c.Fragment
			}
			if c.Action == w.Action && c.TargetID == w.Target && strings.Contains(c.Title+"\n"+text, w.Topic) {
				edges[i][j] = match
			}
		}
	}
	if i := firstUnmatched(edges, len(result.Changes), false, false, false); i >= 0 {
		w := gold[i]
		binaryScore(sc, false, "", fmt.Sprintf("主题 %q 未作为独立的 %s 项归入 %s", w.Topic, w.Action, w.Target))
		return
	}
	if in.Trace == nil {
		unscored(sc, "UNKNOWN", "缺少预览前后原文比对证据")
		return
	}
	unchanged, ok := in.Trace.Metadata["preview_unchanged"].(bool)
	if !ok {
		unscored(sc, "UNKNOWN", "缺少预览前后原文比对证据")
		return
	}
	binaryScore(sc, unchanged, "全部主题归属正确，预览前后原文一致", "生成预览时原文已发生变化")
}
