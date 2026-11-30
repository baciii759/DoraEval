import test from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { DoraEvalClient, errorInfo, redact } from '../src/index.ts'

test('uploads complete failed calls and reads current trace logs through SDK', async () => {
  let uploaded, reads = 0
  const server = createServer(async (req, res) => {
    res.setHeader('Content-Type', 'application/json')
    if (req.method === 'POST') {
      let body = ''; for await (const data of req) body += data
      uploaded = JSON.parse(body); res.end('{}'); return
    }
    assert.equal(new URL(req.url, 'http://localhost').searchParams.get('project_id'), 'test-project')
    res.end(JSON.stringify({ trace: { id: 'tr_error' }, entries: [], revision: ++reads }))
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  try {
    const client = new DoraEvalClient({ baseUrl: `http://127.0.0.1:${server.address().port}`, projectId: 'test-project' })
    const trace = client.startTrace('failed task', 'full question', { metadata: { 'folio.turn_id': 'turn-test' } })
    const error = Object.assign(new Error('original provider error'), { status: 429, request_id: 'req-original', body: { api_key: 'hidden-key' } })
    await assert.rejects(trace.recordTool('provider HTTP', { instructions: 'complete context', Authorization: 'Bearer hidden-auth' }, async () => { throw error }))
    await trace.flush('partial output', 'ERROR', error)
    const raw = JSON.stringify(uploaded)
    for (const secret of ['hidden-key', 'hidden-auth']) assert.ok(!raw.includes(secret))
    for (const detail of ['complete context', 'stacktrace', 'req-original', '429', 'partial output', 'turn-test']) assert.ok(raw.includes(detail))
    assert.ok((await client.getTraceLogs('tr_error')).revision < (await client.getTraceLogs('tr_error')).revision)
    assert.equal(redact({ headers: { 'X-API-Key': 'secret' } }).headers['X-API-Key'], '[REDACTED]')
    assert.equal(errorInfo(error).httpStatus, 429)
  } finally { await new Promise(resolve => server.close(resolve)) }
})
