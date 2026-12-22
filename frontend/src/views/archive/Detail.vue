<script setup lang="ts">
import { computed, ref, watch, nextTick, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import * as archive from '@/api/smart-archive'
import { archiveDocumentStages } from '../legal/smartArchiveDocuments'
import * as api from './client'
const props = defineProps<{
  doc: archive.ArchiveDocument
  docs: archive.ArchiveDocument[]
  templates: api.Template[]
  editable: boolean
  reminders: archive.ArchiveReminder[]
}>()
const emit = defineEmits(['reload', 'close', 'open', 'ask'])
const { locale, t } = useI18n()
const l = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const history = ref<api.History>()
const evidence = ref('')
const marker = ref<HTMLElement>()
const original = ref('')
const tags = ref('')
const status = ref('')
const link = ref('')
const edits = ref<Record<string, string>>({})
const template = computed(() => props.templates.find((v) => v.id === props.doc.template_id))
const definition = computed<api.Definition>(() =>
  template.value ? JSON.parse(template.value.definition) : { fields: [], states: [] },
)
const keys = computed(() =>
  Array.from(
    new Set([
      ...Object.keys(props.doc.extracted_fields || {}),
      ...definition.value.fields.map((f) => f.name),
    ]),
  ),
)
const pieces = computed(() => {
  const text = history.value?.text || ''
  const i = evidence.value ? text.indexOf(evidence.value) : -1
  return i === -1 ? [text, '', ''] : [text.slice(0, i), evidence.value, text.slice(i + evidence.value.length)]
})
function revoke() {
  if (original.value) URL.revokeObjectURL(original.value)
  original.value = ''
}
onUnmounted(revoke)
watch(
  () => props.doc.id,
  async (id) => {
    revoke()
    evidence.value = ''
    history.value = undefined
    edits.value = {}
    link.value = ''
    tags.value = props.doc.tags || ''
    status.value = props.doc.business_status || ''
    const res = await api.history(id)
    if (id === props.doc.id) history.value = res.data
  },
  { immediate: true },
)
async function locate(key: string) {
  evidence.value = props.doc.evidence?.find((e) => e.field_name === key && !e.is_manual)?.quote || ''
  await nextTick()
  marker.value?.scrollIntoView({ block: 'center' })
}
async function preview() {
  const id = props.doc.id
  const blob = await archive.getArchiveDocumentPreview(id)
  if (id !== props.doc.id) return
  revoke()
  original.value = URL.createObjectURL(blob)
}
async function save(extra: api.Metadata = {}) {
  const id = props.doc.id
  try {
    if (Object.keys(edits.value).length) await archive.updateArchiveDocument(id, edits.value)
    await api.metadata(id, { tags: tags.value, status: status.value, ...extra })
    emit('reload')
    emit('close')
  } catch {
    MessagePlugin.error(l('保存失败，请核对权限及字段', 'Check access and field values'))
  }
}
function other(id: string) {
  return props.docs.find((d) => d.id === id)
}
</script>
<template>
  <div class="detail" role="dialog" aria-modal="true" :aria-label="doc.title" @keydown.esc="emit('close')">
    <header>
      <h2>{{ doc.title }}</h2>
      <button @click="emit('ask', doc)">{{ l('问这份档案', 'Ask about this record') }}</button
      ><button @click="emit('close')">{{ l('关闭', 'Close') }} ×</button>
    </header>
    <div class="panes">
      <section class="source">
        <button @click="preview">{{ l('查看原文件', 'View original') }}</button>
        <template v-if="original">
          <a :href="original" :download="doc.file_name">{{ doc.file_name }}</a>
          <iframe v-if="doc.file_type.includes('pdf')" :src="original" title="PDF" />
          <img v-else-if="/png|jpe?g|webp/i.test(doc.file_type)" :src="original" :alt="doc.title" />
        </template>
        <pre>{{pieces[0]}}<mark v-if="pieces[1]" ref="marker">{{pieces[1]}}</mark>{{pieces[2]}}</pre>
      </section>
      <section>
        <h3>{{ template?.name || t('smartArchive.documentTypes.' + doc.document_type) }}</h3>
        <details open data-testid="archive-detail-stages">
          <summary>{{ t('smartArchive.taskProgress') }}</summary>
          <ol>
            <li v-for="stage in archiveDocumentStages(doc)" :key="stage.id">
              <span>{{ t('smartArchive.stageLabels.' + stage.id) }}</span
              ><span style="margin-left: 1em">{{ t('smartArchive.stageStates.' + stage.state) }}</span>
            </li>
          </ol>
        </details>
        <p v-if="doc.error_message">{{ doc.error_message }}</p>
        <div v-if="editable" class="tools">
          <select
            :value="doc.document_type"
            @change="edits.document_type = ($event.target as HTMLSelectElement).value"
          >
            <option
              v-for="k in [
                'contract',
                'loan_agreement',
                'outbound_order',
                'return_order',
                'renewal',
                'payment',
                'delivery',
                'other',
              ]"
              :key="k"
              :value="k"
            >
              {{ t('smartArchive.documentTypes.' + k) }}
            </option>
          </select>
          <button
            v-if="doc.mirror_status === 'failed'"
            @click="archive.retryArchiveDocumentMirror(doc.id).then(() => emit('reload'))"
          >
            {{ l('重试索引', 'Retry indexing') }}
          </button>
          <button
            v-if="['parsing', 'extracting', 'linking'].includes(doc.extraction_status)"
            @click="
              archive.cancelArchiveDocumentExtraction(doc.id).then(() => {
                emit('reload')
                emit('close')
              })
            "
          >
            {{ l('取消解析', 'Cancel parsing') }}
          </button>
        </div>
        <div class="tools">
          <input v-model="tags" :disabled="!editable" :placeholder="l('标签', 'Tags')" />
          <input
            v-model="status"
            :disabled="!editable"
            list="states"
            :placeholder="l('业务状态', 'Business status')"
          />
          <datalist id="states">
            <option v-for="s in definition.states" :key="s">{{ s }}</option>
          </datalist>
        </div>
        <div v-for="key in keys" :key="key" class="field">
          <button @click="locate(key)">{{ key }}</button>
          <input
            :disabled="!editable"
            :value="edits[key] ?? doc.extracted_fields?.[key]"
            @change="edits[key] = ($event.target as HTMLInputElement).value"
          />
          <small v-for="e in doc.evidence?.filter((e) => e.field_name === key)" :key="e.id"
            >{{ Math.round(e.confidence * 100) }}% · {{ e.quote }}</small
          >
        </div>
        <div v-if="editable" class="tools">
          <button class="primary" @click="save()">{{ l('保存', 'Save') }}</button>
          <button v-if="doc.extraction_status === 'needs_review'" @click="save({ review: true })">
            {{ l('确认复核', 'Confirm review') }}
          </button>
        </div>
        <h3>{{ l('关联档案', 'Linked records') }}</h3>
        <div v-for="r in doc.links?.filter((v) => v.link_status !== 'rejected')" :key="r.id" class="tools">
          <template
            v-for="id in [r.to_document_id === doc.id ? r.from_document_id : r.to_document_id]"
            :key="id"
          >
            <button :disabled="!other(id)" @click="emit('open', other(id))">
              {{ other(id)?.title || id }}
            </button>
            <button v-if="editable && r.link_status === 'pending'" @click="save({ link: id })">
              {{ l('确认', 'Confirm') }}
            </button>
            <button v-if="editable" @click="save({ link: id, reject: true })">
              {{ l('解除', 'Unlink') }}
            </button>
          </template>
        </div>
        <div v-if="editable" class="tools">
          <select v-model="link">
            <option value="">{{ l('选择档案', 'Select record') }}</option>
            <option v-for="d in docs.filter((v) => v.id !== doc.id)" :key="d.id" :value="d.id">
              {{ d.title }}
            </option>
          </select>
          <button :disabled="!link" @click="save({ link })">{{ l('关联', 'Link') }}</button>
        </div>
        <h3>{{ l('提醒事项', 'Reminders') }}</h3>
        <p v-for="r in reminders.filter((r) => r.document_id === doc.id)" :key="r.id">
          {{ r.title }} · {{ r.status }}
        </p>
        <button v-if="editable" @click="save({ close: true })">
          {{ l('确认状态并结束本档案的全部进行中提醒', 'Confirm status and end active reminders') }}
        </button>
        <h3>{{ l('操作记录', 'History') }}</h3>
        <details v-for="v in history?.changes" :key="v.created_at">
          <summary>{{ v.created_at }} · {{ v.actor }}</summary>
          <pre>{{ v.detail }}</pre>
        </details>
      </section>
    </div>
  </div>
</template>
