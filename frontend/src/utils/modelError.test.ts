import assert from 'node:assert/strict'
import test from 'node:test'

import { extractNativeModelName, formatModelError } from './modelError.ts'

test('extractNativeModelName strips v-scheduler and model-hub prefixes', () => {
  assert.equal(extractNativeModelName('v-scheduler/ollama-embedding/bge-m3:latest'), 'bge-m3:latest')
  assert.equal(extractNativeModelName('v-scheduler/ollama-rerank/qllama/bge-reranker-v2-m3:q8_0'), 'qllama/bge-reranker-v2-m3:q8_0')
  assert.equal(extractNativeModelName('model-hub/bge-m3:latest'), 'bge-m3:latest')
  assert.equal(extractNativeModelName('text-embedding-3-small'), 'text-embedding-3-small')
})

test('formatModelError maps unknown model or upstream to zh-CN and preserves raw diagnostic', () => {
  const raw = 'HTTP 404: {"error":{"code":"NOT_FOUND","message":"unknown model or upstream"}}'
  const res = formatModelError(raw, 'zh-CN', 'v-scheduler/ollama-embedding/bge-m3:latest', 'Embedding')
  assert.equal(res.isFriendly, true)
  assert.equal(res.code, 'SCHEDULER_MODEL_NOT_INSTALLED')
  assert.equal(res.modelName, 'bge-m3:latest')
  assert.match(res.message, /向量模型 bge-m3:latest/)
  assert.match(res.message, /V-Scheduler/)
  assert.doesNotMatch(res.message, /unknown model or upstream/)
  assert.equal(res.rawError, raw)
})

test('formatModelError maps structured backend error to English locale', () => {
  const res = formatModelError(
    {
      error: '向量模型 bge-m3:latest 尚未安装或未就绪，请在 V-Scheduler 中下载该模型后重试。',
      error_en: 'Embedding model bge-m3:latest is not installed or ready yet. Download it in V-Scheduler and retry.',
      error_code: 'SCHEDULER_MODEL_NOT_INSTALLED',
      model_name: 'bge-m3:latest',
      raw_error: 'HTTP 404: unknown model or upstream',
    },
    'en-US',
  )
  assert.equal(res.isFriendly, true)
  assert.match(res.message, /Embedding model bge-m3:latest is not installed/)
  assert.equal(res.rawError, 'HTTP 404: unknown model or upstream')
})
