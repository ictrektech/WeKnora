import assert from 'node:assert/strict'
import test from 'node:test'
import { captionPosition, createTranscript, transcriptRows } from './audioTranscript'

function chunk(i: number) {
  return { knowledge_id: 'doc', content: String(i),
    source_locators: [{ type: 'time', start_ms: i * 1000, end_ms: i * 1000 + 900, source_hash: 'v1' }] }
}

test('merge overlapping Unicode splits, keep distinct times, reject stale, missing and unrelated locators', () => {
  const rows = transcriptRows([
    { ...chunk(0), content: '甲🎤乙', start_at: 0, end_at: 3 },
    { ...chunk(0), content: '乙丙', start_at: 2, end_at: 4 },
    { ...chunk(1), knowledge_id: 'other' },
    { ...chunk(2), source_locators: [] },
    { ...chunk(3), source_locators: [{ type: 'time', end_ms: 4000, source_hash: 'v2' }] },
    chunk(4),
  ], 'doc', 'v1')
  assert.deepEqual(rows, [{ start: 0, end: .9, text: '甲🎤乙丙' }, { start: 4, end: 4.9, text: '4' }])
  assert.deepEqual(captionPosition(rows, 0), { previous: -1, current: 0, next: 1 })
  assert.deepEqual(captionPosition(rows, .9), { previous: 0, current: -1, next: 1 })
  assert.deepEqual(captionPosition(rows, 4), { previous: 0, current: 1, next: -1 })
  assert.deepEqual(captionPosition(rows, 5), { previous: 1, current: -1, next: -1 })
})

test('load across a page boundary, extend, then seek far away without reading intervening pages', async () => {
  const calls: number[] = []
  const source = createTranscript({ initialIndex: 999, pageSize: 25, read: async page => {
    calls.push(page)
    return { total: 20000, data: Array.from({ length: 25 }, (_, i) => chunk((page - 1) * 25 + i)) }
  } }, 'doc')
  const result = await source.locate(999)
  source.accept(result)
  assert.deepEqual(calls, [40, 41])
  assert.equal(result.rows.length, 11)
  assert.equal(result.rows[5].text, '999')
  assert.equal(result.rows[6].text, '1000')
  source.accept(await source.extend(-1))
  const earlier = await source.extend(-1)
  assert.equal(earlier.rows[0].text, '950')
  const distant = await source.locate(19999)
  assert.equal(distant.after, false)
  assert.equal(distant.rows.at(-1)?.text, '19999')
  assert.ok(calls.length < 16)
})

test('retry failed pages and recover from an index beyond the last page', async () => {
  let fail = true
  const source = createTranscript({ pageSize: 25, initialIndex: 60, read: async page => {
    if (fail) throw Error('offline')
    return { total: 1, data: page === 1 ? [chunk(0)] : [] }
  } }, 'doc')
  await assert.rejects(source.locate(0))
  fail = false
  assert.equal((await source.locate(0)).rows[0].text, '0')
})
