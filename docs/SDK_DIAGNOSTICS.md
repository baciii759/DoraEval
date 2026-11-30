# 调用日志与错误诊断

DoraEval 在原有 Trace / Observation 中保存调用详情，不另建错误日志库。新版 Go、Python 和 TypeScript SDK 可上报结构化请求、响应、异常、调用栈与父子步骤，并查询原始记录。

## 查询调用日志

`GET /api/v1/traces/:id/logs?project_id=...` 返回 `{trace, entries}`，按调用开始时间排序。`GET /api/v1/traces` 支持 `session_id`、`turn_id` 和 `status` 过滤；轮次标识取自 Trace metadata 的 `folio.turn_id`。查询结果不使用 SDK 资源缓存。

Go：`client.GetTraceLogs(ctx, traceID)`，列表使用 `client.ListTraces(ctx, doraeval.TraceQuery{SessionID: sessionID, TurnID: turnID})`。

Python：`client.get_trace_logs(trace_id)`；TypeScript：`client.getTraceLogs(traceId)`。

## 上报字段

- `doraeval.call.request`：调用时的系统规则、消息、模型、预算及附件引用。
- `doraeval.call.response`：完整响应、HTTP 状态、请求 ID 与供应商错误。
- `doraeval.error`：异常类型、消息、调用栈和原因。
- `doraeval.events`：重试、预处理和流式进度。

Go Span 支持 `SetRequest`、`SetResponse`、`RecordError`、`AddEvent`。`StartChildSpan` 指定父步骤。Python Span 支持 `set_request`、`set_response`、`record_exception`，上下文管理器自动采集异常。TypeScript 的 `addSpan` 可传上述结构化 attributes；`recordTool` 自动采集失败调用，`flush(output, 'ERROR', error)` 采集根异常。

SDK 和服务端在保存前过滤常见鉴权字段、Bearer token、密钥和含凭据的 URL。文本上下文可能包含业务数据，部署时应使用现有访问控制。二进制附件宜保存哈希及引用，避免将大文件复制到日志。

Trace 详情新增「调用日志」，支持逐步查看、刷新和导出。标准 OTLP `exception` 事件的调用栈也会展示。旧调用未上报的请求或错误字段无法补录；网络中断后未能观察到的供应商内部步骤同样无法还原。

## 本地检查

```sh
go -C backend test -race ./...
go -C sdk/go test -race ./...
PYTHONPATH=sdk/python python3 -m unittest discover -s sdk/python/tests -v
node --experimental-strip-types --test sdk/typescript/test/*.test.mjs
npm --prefix frontend ci
npm --prefix frontend run build
```
