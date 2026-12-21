import { citationInterval } from './audioCitation'
import { parseSourceLocators } from './sourceLocator'

export type Caption = { start: number; end: number; text: string }
type Chunk = {
  knowledge_id: string
  content: string
  source_locators?: unknown
  start_at?: number
  end_at?: number
}
type Page = { data: Chunk[]; total: number }
export type TranscriptSource = {
  pageSize: number
  initialIndex?: number
  read: (page: number) => Promise<Page>
}

export function transcriptRows(chunks: Chunk[], knowledgeId: string, hash?: string): Caption[] {
  const rows = new Map<string, Caption>()
  const ends = new Map<string, number>()
  for (const chunk of chunks) {
    if (chunk.knowledge_id !== knowledgeId) continue
    const times = parseSourceLocators(chunk.source_locators)
      .filter(loc => loc.type === 'time' && (!hash || !loc.source_hash || loc.source_hash === hash))
    for (const loc of times) {
      const interval = citationInterval([loc])
      if (!interval) continue
      const { start, end, quote } = interval
      const key = start + '/' + end
      const text = (times.length > 1 ? quote : chunk.content || quote) || ''
      if (!text.trim()) continue
      const prior = rows.get(key)
      if (!prior) rows.set(key, { start, end, text })
      else if (!prior.text.endsWith(text)) {
        // Long captions can span overlapping chunks. Offsets count Unicode code points.
        const overlap = Math.max(0, (ends.get(key) ?? 0) - (chunk.start_at ?? ends.get(key) ?? 0))
        prior.text += Array.from(text).slice(overlap).join('')
      }
      if (chunk.end_at != null) ends.set(key, chunk.end_at)
    }
  }
  return [...rows.values()].sort((a, b) => a.start - b.start || a.end - b.end)
}

// In a pause between utterances neither row is active. Navigation still
// targets the nearest utterance on the requested side of the pause.
export function captionPosition(rows: Caption[], time: number) {
  const next = rows.findIndex(row => row.start > time)
  const i = (next < 0 ? rows.length : next) - 1
  const current = i >= 0 && time < rows[i].end ? i : -1
  return { current, previous: current < 0 ? i : i - 1, next }
}

export function createTranscript(source: TranscriptSource, knowledgeId: string, hash?: string) {
  const pages = new Map<number, Promise<Page>>()
  let last = Infinity
  let current: Awaited<ReturnType<typeof readWindow>>
  let hint = Math.max(1, Math.floor((source.initialIndex ?? 0) / source.pageSize) + 1)

  async function read(page: number) {
    if (!pages.has(page)) {
      pages.set(page, source.read(page).catch(err => {
        pages.delete(page)
        throw err
      }))
    }
    const result = await pages.get(page)!
    last = Math.max(1, Math.ceil(result.total / source.pageSize))
    return result.data
  }

  async function readWindow(lo: number, hi: number, time?: number) {
    const chunks = await Promise.all(Array.from({ length: hi - lo + 1 }, (_, i) => read(lo + i)))
    const all = transcriptRows(chunks.flat(), knowledgeId, hash)
    const { current, next } = captionPosition(all, time ?? 0)
    const center = current >= 0 ? current : next >= 0 ? next : all.length
    const start = time == null ? 0 : Math.max(0, center - 5)
    const stop = time == null ? all.length : center + 6
    return {
      rows: all.slice(start, stop), lo, hi,
      before: start > 0 || lo > 1, after: stop < all.length || hi < last,
      clippedBefore: start > 0, clippedAfter: stop < all.length,
    }
  }

  // Use the chunk index as a hint only. Deleted chunks and non-text chunks
  // can shift page boundaries. A distant seek searches by time, not by duration.
  async function locate(time: number) {
    let lo = 1
    let hi = Infinity
    let page = hint
    while (lo <= hi) {
      const rows = transcriptRows(await read(page), knowledgeId, hash)
      hi = Math.min(hi, last)
      if (page > last) page = last
      else if (!rows.length || time < rows[0].start) hi = page - 1
      else if (time >= rows[rows.length - 1].end) lo = page + 1
      else break
      if (lo <= hi) page = Math.floor((lo + hi) / 2)
    }
    page = Math.max(1, Math.min(page, last))
    const center = await readWindow(page, page)
    const { previous, next } = captionPosition(center.rows, time)
    return readWindow(previous < 4 ? Math.max(1, page - 1) : page,
      next < 0 || center.rows.length - next < 5 ? Math.min(last, page + 1) : page, time)
  }

  return {
    locate,
    extend(direction: number) {
      const { lo, hi, clippedBefore, clippedAfter } = current
      return readWindow(
        direction < 0 && !clippedBefore ? Math.max(1, lo - 1) : lo,
        direction > 0 && !clippedAfter ? Math.min(last, hi + 1) : hi,
      )
    },
    accept(result: typeof current) {
      current = result
      hint = result.lo
      // Keep adjacent pages for backtracking, release far-away seek probes.
      for (const page of pages.keys()) {
        if (page < result.lo - 1 || page > result.hi + 1) pages.delete(page)
      }
    },
  }
}
