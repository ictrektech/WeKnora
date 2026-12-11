import assert from 'node:assert/strict'
import test from 'node:test'

import { shouldRefreshWikiStatusAfterKnowledgePoll } from './wikiStatusRefresh.ts'

test('refreshes wiki status when a polled document leaves an in-flight state', () => {
  assert.equal(
    shouldRefreshWikiStatusAfterKnowledgePoll(
      { parse_status: 'finalizing', summary_status: 'processing' },
      { parse_status: 'completed', summary_status: 'completed' },
    ),
    true,
  )
})

test('refreshes wiki status when parsing has completed with a failed summary', () => {
  const partial = { parse_status: 'completed', summary_status: 'failed', display_status: 'partial' }
  assert.equal(
    shouldRefreshWikiStatusAfterKnowledgePoll(
      { parse_status: 'completed', summary_status: 'processing' },
      partial,
    ),
    true,
  )
})

test('does not refresh wiki status for ordinary in-flight polling updates', () => {
  assert.equal(
    shouldRefreshWikiStatusAfterKnowledgePoll(
      { parse_status: 'pending' },
      { parse_status: 'processing' },
    ),
    false,
  )
})
