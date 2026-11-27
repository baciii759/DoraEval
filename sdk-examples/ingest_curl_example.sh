#!/usr/bin/env bash
set -euo pipefail

echo "Sending native batch trace to AgentEval Hub..."
curl -s -X POST http://localhost:8080/api/v1/ingest/batch \
  -H "Content-Type: application/json" \
  -d '{
    "traces": [
      {
        "name": "OrderRefundAgent",
        "agent_version": "SupportAgent-v2.0",
        "session_id": "sess_demo_curl",
        "input": "订单 ORD-2026-881 少发了一件商品，请核实并部分退款",
        "output": "已核实物流重量异常，为您发起部分退款 ¥89.00，预计 1-3 个工作日原路退回。",
        "status": "OK",
        "tags": ["curl-sdk", "refund"],
        "observations": [
          {"type": "PLAN", "name": "plan_refund_check", "latency_ms": 220, "input": "Plan steps", "output": "1. query_order 2. check_logistics 3. issue_refund"},
          {"type": "TOOL", "name": "query_order", "latency_ms": 310, "input": "{\"order_id\":\"ORD-2026-881\"}", "output": "{\"items\":3,\"amount\":267}"},
          {"type": "TOOL", "name": "issue_refund", "latency_ms": 420, "input": "{\"order_id\":\"ORD-2026-881\",\"amount\":89}", "output": "{\"refund_id\":\"RF-901\",\"status\":\"approved\"}"},
          {"type": "LLM", "name": "generate_final_reply", "model": "gpt-4o", "provider": "openai", "latency_ms": 680, "input_tokens": 510, "output_tokens": 112, "cost_usd": 0.0028}
        ]
      }
    ]
  }'
echo ""
