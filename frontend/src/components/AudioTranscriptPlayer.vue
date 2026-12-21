<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { citationInterval, cueCitation } from '@/utils/audioCitation'
import { captionPosition, createTranscript, type Caption, type TranscriptSource } from '@/utils/audioTranscript'
import type { SourceLocateRequest } from '@/utils/sourceLocator'

const props = defineProps<{
  src: string
  fileName: string
  active: boolean
  locate?: SourceLocateRequest | null
  knowledgeId?: string
  readPage?: TranscriptSource['read']
  pageSize?: number
}>()
const emit = defineEmits<{ unavailable: [] }>()
const audio = ref<HTMLAudioElement>()
const list = ref<HTMLElement>()
const rows = shallowRef<Caption[]>([])
const time = ref(0)
const invalid = ref(false)
const failed = ref(false)
const mediaError = ref(false)
const busy = ref(false)
const before = ref(false)
const after = ref(false)
const citation = computed(() => invalid.value ? undefined : citationInterval(props.locate?.locators ?? []))
const position = computed(() => captionPosition(rows.value, time.value))
const activeRow = computed(() => rows.value[position.value.current])
let cue: ReturnType<typeof cueCitation> | undefined
let transcript: ReturnType<typeof createTranscript> | undefined
let generation = 0

function clock(seconds: number) {
  return [Math.floor(seconds / 60), Math.floor(seconds % 60)].map(n => String(n).padStart(2, '0')).join(':')
}

function isCited(row: Caption) {
  return row.start === citation.value?.start && row.end === citation.value?.end
}

function follow() {
  const box = list.value
  const row = box?.querySelector<HTMLElement>('[aria-current="true"]')
  if (!box || !row) return
  const offset = row.offsetTop - box.scrollTop
  if (offset < 0 || offset + row.offsetHeight > box.clientHeight) {
    box.scrollTop = row.offsetTop - Math.max(0, (box.clientHeight - row.offsetHeight) / 2)
  }
}
watch(activeRow, (row, previous) => {
  if (row?.start !== previous?.start) follow()
}, { flush: 'post' })

async function load(direction = 0) {
  if (!transcript || (direction && busy.value)) return
  const id = ++generation
  busy.value = true
  failed.value = false
  try {
    const result = await (direction ? transcript.extend(direction) : transcript.locate(time.value))
    if (id !== generation) return
    transcript.accept(result)
    const anchor = list.value?.querySelector<HTMLElement>('.caption')
    const top = anchor?.offsetTop ?? 0
    rows.value = result.rows
    before.value = result.before
    after.value = result.after
    await nextTick()
    if (id !== generation) return
    if (!direction) follow()
    else if (anchor?.isConnected && list.value) list.value.scrollTop += anchor.offsetTop - top
  } catch {
    if (id === generation) failed.value = true
  } finally {
    if (id === generation) busy.value = false
  }
}

function onScroll() {
  const box = list.value
  if (!box || busy.value || failed.value || box.scrollHeight <= box.clientHeight) return
  if (before.value && box.scrollTop < 16) void load(-1)
  else if (after.value && box.scrollHeight - box.clientHeight - box.scrollTop < 16) void load(1)
}

function sync(seek = false) {
  if (!audio.value || !citation.value) return
  time.value = audio.value.currentTime
  const { previous, next } = position.value
  if (seek && ((previous < 0 && before.value) || (next < 0 && after.value) || busy.value)) {
    void load()
  } else if (!busy.value && !failed.value && rows.value.length) {
    // Recenter during long playback to bound the rendered transcript.
    const nearStart = before.value && previous < 1
    const nearEnd = after.value && (next < 0 || next >= rows.value.length - 2)
    if (nearStart || nearEnd) {
      const direction = nearStart ? -1 : 1
      void load(rows.value.length > 100 ? 0 : direction)
    }
  }
}

function jump(start: number) {
  cue?.jump(start)
  sync(true)
  void nextTick(follow)
}

async function excerpt() {
  mediaError.value = false
  const current = cue
  try {
    await current?.play()
  } catch {
    if (current === cue) mediaError.value = true
  }
}

function reset() {
  generation++
  cue?.dispose()
  audio.value?.pause()
  cue = undefined
  transcript = undefined
  rows.value = []
  busy.value = false
  failed.value = false
  mediaError.value = false
  invalid.value = false
  before.value = false
  after.value = false
}

watch([audio, () => props.active, () => props.src, () => props.knowledgeId, () => props.locate], () => {
  reset()
  const range = citation.value
  if (!props.active || !audio.value || !range) return
  time.value = range.start
  cue = cueCitation(audio.value, range.start, range.end, () => {
    invalid.value = true
    emit('unavailable')
  })
  if (props.readPage && props.pageSize && props.knowledgeId && !invalid.value) {
    const hash = props.locate?.locators.find(l => l.type === 'time')?.source_hash
    transcript = createTranscript({
      read: props.readPage, pageSize: props.pageSize, initialIndex: props.locate?.chunkIndex,
    }, props.knowledgeId, hash)
    void load()
  }
}, { flush: 'post' })

onBeforeUnmount(reset)
defineExpose({ focus: (options?: FocusOptions) => audio.value?.focus(options) })
</script>

<template>
  <section class="audio-transcript">
    <div class="file"><t-icon name="sound" size="20px" />{{ fileName }}</div>
    <audio ref="audio" :src="src" controls :aria-label="fileName"
      @timeupdate="sync()" @seeking="sync(true)" @error="mediaError = true" />
    <p v-if="mediaError" role="alert">{{ $t('preview.audioNotSupported') }}</p>
    <template v-if="citation">
      <div class="actions">
        <t-button size="small" variant="outline" @click="excerpt">
          {{ $t('preview.playCitation') }} · {{ clock(citation.start) }} – {{ clock(citation.end) }}
        </t-button>
        <t-button size="small" variant="text" @click="jump(citation.start)">{{ $t('preview.backToCitation') }}</t-button>
      </div>
      <div v-if="rows.length" class="actions">
        <t-button size="small" theme="default" :disabled="position.previous < 0"
          @click="jump(rows[position.previous].start)">{{ $t('preview.previousSentence') }}</t-button>
        <t-button size="small" theme="default" :disabled="position.next < 0"
          @click="jump(rows[position.next].start)">{{ $t('preview.nextSentence') }}</t-button>
      </div>
      <p v-if="failed" role="alert">{{ $t('knowledgeBase.chunkLoadFailed') }}
        <t-button variant="text" size="small" @click="load()">{{ $t('preview.retry') }}</t-button>
      </p>
      <div v-if="rows.length" ref="list" class="captions" :aria-busy="busy" @scroll="onScroll">
        <button v-if="before" class="more" :disabled="busy" @click="load(-1)">{{ $t('preview.earlierSentences') }}</button>
        <button v-for="row in rows" :key="row.start + '/' + row.end" class="caption"
          :aria-current="row === activeRow" @click="jump(row.start)">
          <span class="stamp">{{ clock(row.start) }}</span>
          <span><strong v-if="isCited(row)">{{ $t('preview.citedSentence') }}</strong>{{ row.text }}</span>
        </button>
        <button v-if="after" class="more" :disabled="busy" @click="load(1)">{{ $t('preview.laterSentences') }}</button>
      </div>
      <p v-else-if="citation.quote || locate?.scope">{{ citation.quote || locate?.scope }}</p>
    </template>
    <p v-else-if="locate">{{ $t('preview.noAudioTime') }}</p>
  </section>
</template>

<style scoped>
.audio-transcript {
  width: min(100%, 680px);
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: var(--app-text-base);
  color: var(--td-text-color-primary);
  overflow-wrap: anywhere;
}
audio { width: 100%; flex: none; }
.file, .actions { display: flex; align-items: center; justify-content: center; gap: 8px; flex-wrap: wrap; }
.file { font-weight: 600; }
.captions {
  position: relative;
  overflow: auto;
  overflow-anchor: none;
  min-height: 120px;
  max-height: 55vh;
  border-top: 1px solid var(--td-component-stroke);
  padding-block: 6px;
}
button {
  display: block;
  width: 100%;
  font: inherit;
  color: inherit;
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
  padding: 10px;
}
button:hover { background: var(--td-bg-color-container-hover); }
.caption { display: flex; gap: 12px; line-height: 1.65; text-align: start; }
.caption[aria-current=true] {
  background: var(--td-brand-color-light);
  box-shadow: inset 3px 0 var(--td-brand-color);
}
.stamp { color: var(--td-text-color-secondary); font-variant-numeric: tabular-nums; }
.more, .caption[aria-current=true] .stamp { color: var(--td-brand-color); }
strong {
  display: inline-block;
  padding: 0 5px;
  margin-right: 6px;
  border-radius: 4px;
  background: var(--app-source-highlight-bg);
  font-size: var(--app-text-sm);
}
</style>
