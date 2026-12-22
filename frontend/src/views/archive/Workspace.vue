<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useArchiveAccess } from '@/stores/archiveAccess'
import { listMembers, type TenantMember } from '@/api/tenant/members'
import * as a from '@/api/smart-archive'
import * as api from './client'
import Detail from './Detail.vue'
import Settings from './Settings.vue'

const { locale, t } = useI18n()
const l = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const router = useRouter(),
  auth = useAuthStore(),
  access = useArchiveAccess()
const admin = computed(() => auth.hasRole('admin'))
const edit = computed(() => auth.hasRole('contributor'))
const tab = ref('home'),
  dir = ref('*'),
  term = ref(''),
  kind = ref(''),
  business = ref(''),
  sort = ref('updated_at'),
  desc = ref(true)
const docs = ref<a.ArchiveDocument[]>([]),
  archived = ref<a.ArchiveDocument[]>([]),
  trash = ref<a.ArchiveDocument[]>([])
const members = ref<TenantMember[]>([]),
  parties = ref<a.ArchiveCustomer[]>([])
const templates = ref<api.Template[]>([]),
  folders = ref<api.Folder[]>([]),
  writable = ref<string[]>([])
const candidates = ref<a.ArchiveReminderCandidate[]>([]),
  reminders = ref<a.ArchiveReminder[]>([]),
  notices = ref<a.ArchiveNotification[]>([])
const selected = ref<string[]>([]),
  detail = ref<a.ArchiveDocument>(),
  recent = ref<string[]>([])
const question = ref(''),
  reply = ref(''),
  sources = ref<a.ArchiveDocument[]>([]),
  asking = ref(false)
const files = ref<HTMLInputElement>(),
  directory = ref<HTMLInputElement>(),
  importing = ref(false),
  uploadType = ref('')
const jobs = ref<{ file: File; state: string; failed: boolean }[]>([])
const permissions = ref(false),
  grants = ref<Record<string, string>>({})
const hidden = ref<string[]>([]),
  view = ref(''),
  views = ref<Record<string, any>>({})
const storageKey = computed(() => 'archive-views:' + auth.effectiveTenantId + ':' + auth.user?.id)
const canWrite = (id = '') => edit.value && writable.value.includes(id)
const target = computed(() => (dir.value === '*' ? '' : dir.value))
const busy = ref(false)
let generation = 0
let timer: number | undefined
function fail() {
  MessagePlugin.error(l('操作失败，请检查权限、模型或网络', 'Check access, models or network'))
}
async function reload() {
  const ticket = ++generation
  try {
    const [ws, d, c, r, p, n, ar, tr] = await Promise.all([
      api.workspace(),
      a.listArchiveDocuments(),
      a.listArchiveReminderCandidates(),
      a.listArchiveReminders(),
      a.listArchiveCustomers(),
      a.listArchiveNotifications(),
      a.listArchiveDocuments('', true),
      admin.value ? api.trash() : null,
    ])
    if (ticket !== generation) return
    matches.value = null
    folders.value = ws.data.folders || []
    templates.value = ws.data.templates || []
    writable.value = ws.data.editable
    docs.value = d.data || []
    candidates.value = c.data || []
    reminders.value = r.data || []
    parties.value = p.data || []
    notices.value = n.data || []
    archived.value = ar.data || []
    trash.value = tr?.data || []
    access.pending = candidates.value.length + review.value.length
    if (detail.value && !all.value.some((x) => x.id === detail.value?.id)) detail.value = undefined
    if (sources.value.some((x) => !docs.value.some((d) => d.id === x.id))) {
      reply.value = ''
      sources.value = []
    }
  } catch {
    if (ticket === generation) {
      docs.value = []
      archived.value = []
      trash.value = []
      matches.value = null
      parties.value = []
      reminders.value = []
      candidates.value = []
      notices.value = []
      folders.value = []
      detail.value = undefined
      reply.value = ''
      sources.value = []
      fail()
    }
  }
}
async function act(fn: () => Promise<unknown>) {
  if (busy.value) return
  busy.value = true
  try {
    await fn()
    selected.value = []
    await reload()
  } catch {
    fail()
  } finally {
    busy.value = false
  }
}
const matches = ref<a.ArchiveDocument[] | null>(null)
let searchTicket = 0
watch(term, () => {
  searchTicket++
  matches.value = null
})
async function search() {
  if (!term.value.trim() || tab.value !== 'docs') return
  const ticket = ++searchTicket
  try {
    const res = await a.searchArchive({
      query: term.value,
      filters: { archived: false },
      page: 1,
      page_size: 100,
    })
    if (ticket === searchTicket) matches.value = res.data.documents || []
  } catch {
    fail()
  }
}
const all = computed(() => [...docs.value, ...archived.value, ...trash.value])
const review = computed(() =>
  docs.value.filter(
    (d) => d.extraction_status === 'needs_review' || d.links?.some((v) => v.link_status === 'pending'),
  ),
)
const dueFilter = ref('')
const outstanding = computed(() =>
  reminders.value.filter((r) => ['snoozed', 'active'].includes(r.status) && r.due_at),
)
const due = (past: boolean) =>
  outstanding.value.filter((r) => {
    const delta = Date.parse(r.snoozed_until || r.due_at!) - Date.now()
    return past ? delta < 0 : delta >= 0 && delta <= 30 * 86400000
  })
const nav = computed(() => [
  ['home', 'dashboard', l('工作概览', 'Overview')],
  ['ask', 'chat', l('档案助手', 'Assistant')],
  ['docs', 'file', l('全部档案', 'All records')],
  ['parties', 'usergroup', l('往来单位', 'Organizations')],
  ['review', 'task', l('待复核', 'Review')],
  ['tasks', 'notification', l('待办提醒', 'Reminders')],
  ['archived', 'folder', l('已归档', 'Archived')],
  ...(admin.value
    ? [
        ['trash', 'delete', l('回收站', 'Trash')],
        ['settings', 'setting', l('档案设置', 'Settings')],
      ]
    : []),
])
function go(id: string, folder = '*') {
  tab.value = id
  dir.value = folder
  dueFilter.value = ''
  matches.value = null
  term.value = ''
  kind.value = ''
  business.value = ''
  selected.value = []
  view.value = ''
  permissions.value = false
}
const builtins = [
  'contract',
  'loan_agreement',
  'outbound_order',
  'return_order',
  'renewal',
  'payment',
  'delivery',
  'other',
]
function typeName(d: a.ArchiveDocument) {
  return (
    templates.value.find((v) => v.id === d.template_id)?.name ||
    t('smartArchive.documentTypes.' + d.document_type)
  )
}
const typeNames = computed(() =>
  Array.from(
    new Set([
      ...builtins.map((k) => t('smartArchive.documentTypes.' + k)),
      ...templates.value.map((v) => v.name),
    ]),
  ),
)
const columns = computed(() => {
  const standard = ['type', 'customer', 'business_status', 'tags', 'extraction_status', 'updated_at']
  const template = templates.value.find((v) => v.name === kind.value)
  return template
    ? [...standard, ...(JSON.parse(template.definition) as api.Definition).fields.map((f) => f.name)]
    : [...standard, 'agreement_number', 'amount', 'expires_at']
})
const labels = computed<Record<string, string>>(() => ({
  type: l('类型', 'Type'),
  customer: l('往来单位', 'Organization'),
  business_status: l('业务状态', 'Business status'),
  tags: l('标签', 'Tags'),
  extraction_status: l('解析状态', 'Extraction'),
  updated_at: l('更新时间', 'Updated'),
  agreement_number: l('编号', 'Number'),
  amount: l('金额', 'Amount'),
  expires_at: l('到期日', 'Expiry'),
}))
function cell(d: a.ArchiveDocument, k: string) {
  if (k === 'type') return typeName(d)
  if (k === 'customer') return d.customer?.name || ''
  if (k === 'extraction_status') return t('smartArchive.extractionStatuses.' + d.extraction_status)
  if (k === 'updated_at') return new Date(d.updated_at).toLocaleString()
  return String(d.extracted_fields?.[k] ?? d[k as keyof a.ArchiveDocument] ?? '')
}
const rows = computed(() => {
  const list =
    tab.value === 'trash'
      ? trash.value
      : tab.value === 'archived'
        ? archived.value
        : tab.value === 'review'
          ? review.value
          : matches.value || docs.value
  return list
    .filter(
      (d) =>
        (dir.value === '*' || (d.folder_id || '') === dir.value) &&
        (!kind.value || typeName(d) === kind.value) &&
        (!business.value || business.value === d.business_status) &&
        (matches.value !== null ||
          [d.title, d.tags, d.customer?.name, d.agreement_number, ...Object.values(d.extracted_fields || {})]
            .join(' ')
            .toLowerCase()
            .includes(term.value.toLowerCase())),
    )
    .sort(
      (a, b) =>
        (desc.value ? -1 : 1) *
        (sort.value === 'updated_at'
          ? a.updated_at.localeCompare(b.updated_at)
          : cell(a, sort.value).localeCompare(cell(b, sort.value), undefined, { numeric: true })),
    )
})
function saveView() {
  const name = prompt(l('视图名称', 'View name'))
  if (!name) return
  views.value[name] = {
    term: term.value,
    kind: kind.value,
    business: business.value,
    dir: dir.value,
    sort: sort.value,
    desc: desc.value,
    hidden: hidden.value,
  }
  localStorage.setItem(storageKey.value, JSON.stringify(views.value))
  view.value = name
}
function applyView() {
  const v = views.value[view.value]
  if (!v) return
  term.value = v.term
  kind.value = v.kind
  business.value = v.business
  dir.value = v.dir
  sort.value = v.sort
  desc.value = v.desc
  hidden.value = [...v.hidden]
}
async function open(d?: a.ArchiveDocument) {
  if (!d) return
  try {
    detail.value = (await a.getArchiveDocument(d.id)).data
    recent.value = [d.id, ...recent.value.filter((id) => id !== d.id)].slice(0, 8)
  } catch {
    fail()
  }
}
function ask(d?: a.ArchiveDocument) {
  sources.value = d
    ? [d]
    : selected.value.length
      ? rows.value.filter((v) => selected.value.includes(v.id))
      : [...rows.value]
  reply.value = ''
  detail.value = undefined
  tab.value = 'ask'
}
async function send() {
  if (!question.value.trim() || !sources.value.length) return
  asking.value = true
  try {
    reply.value = (
      await api.assistant(
        question.value,
        sources.value.map((v) => v.id),
      )
    ).data.answer
  } catch {
    fail()
  } finally {
    asking.value = false
  }
}
async function createFolder() {
  const name = prompt(l('文件夹名称', 'Folder name'))
  if (!name) return
  await act(async () => {
    const f = await api.folder(name, target.value)
    go('docs', f.data.id)
  })
}
function configure(f: api.Folder) {
  go('docs', f.id)
  grants.value = JSON.parse(f.members)
  permissions.value = true
}
async function saveAccess() {
  const f = folders.value.find((v) => v.id === dir.value)
  if (!f) return
  const roles = Object.fromEntries(Object.entries(grants.value).filter(([, v]) => v))
  if (Object.keys(roles).length && auth.user?.id) roles[auth.user.id] = 'edit'
  await act(() => api.folder(f.name, f.parent_id, JSON.stringify(roles), f.id))
  permissions.value = false
}
async function upload(input: FileList | File[] | null) {
  if (!input?.length || importing.value || !canWrite(target.value)) return
  importing.value = true
  const root = target.value,
    template = uploadType.value,
    tenant = auth.effectiveTenantId
  jobs.value = Array.from(input).map((file) => ({ file, state: l('等待上传', 'Waiting'), failed: false }))
  try {
    for (const job of jobs.value) {
      if (auth.effectiveTenantId !== tenant) break
      try {
        let id = root
        for (const name of job.file.webkitRelativePath.split('/').slice(0, -1)) {
          let f = folders.value.find((v) => v.parent_id === id && v.name === name)
          if (!f) {
            f = (await api.folder(name, id)).data
            folders.value.push(f)
          }
          id = f.id
        }
        const result = await a.importArchiveFiles([job.file], (n) => (job.state = n + '%'), id, template)
        job.state = result.data.completed
          ? l('重复或已完成', 'Duplicate or complete')
          : l('已提交', 'Submitted')
      } catch {
        job.state = l('失败', 'Failed')
        job.failed = true
      }
    }
    await reload()
  } finally {
    importing.value = false
    if (files.value) files.value.value = ''
    if (directory.value) directory.value.value = ''
  }
}
async function bulk(action: string) {
  const ids = selected.value.filter((id) => rows.value.some((d) => d.id === id))
  if (!ids.length) return
  if (action === 'archive') {
    const result = await a.bulkArchiveDocuments(ids).catch(() => null)
    if (!result) {
      fail()
      return
    }
    selected.value = result.data.items.filter((v) => !v.success).map((v) => v.id)
    if (result.data.failed) MessagePlugin.warning(l('部分操作失败', 'Some records failed'))
    matches.value = null
    term.value = ''
    await reload()
    return
  }
  if (
    ['delete', 'purge'].includes(action) &&
    !confirm(l('确认删除所选档案？永久删除无法撤销。', 'Delete selected records? Purging cannot be undone.'))
  )
    return
  await act(async () => {
    for (const id of ids) {
      if (action === 'review') await api.metadata(id, { review: true })
      if (action === 'retry') {
        if (uploadType.value) await api.metadata(id, { template_id: uploadType.value })
        await a.retryArchiveDocumentExtraction(id)
      }
      if (action === 'restore') await a.restoreDocument(id)

      if (action === 'delete') await a.deleteArchiveDocument(id)
      if (action === 'purge') {
        const result = await a.bulkPurgeArchiveDocuments([id])
        if (result.data.failed) throw Error('purge')
      }
    }
  })
}
watch([dir, term, kind, business], () => (selected.value = []))
watch(
  () => auth.effectiveTenantId,
  () => {
    generation++
    detail.value = undefined
    docs.value = []
    sources.value = []
    reply.value = ''
    void router.replace('/platform/knowledge-bases')
  },
)
onMounted(async () => {
  try {
    views.value = JSON.parse(localStorage.getItem(storageKey.value) || '{}')
  } catch {
    views.value = {}
  }
  await reload()
  const notice = notices.value.find((item) => item.id === router.currentRoute.value.query.notice)
  if (notice) {
    go('tasks')
    await a.markArchiveNotificationRead(notice.id)
    await open(
      docs.value.find((d) => d.id === reminders.value.find((r) => r.id === notice.reminder_id)?.document_id),
    )
  }
  if (admin.value)
    members.value =
      (await listMembers(Number(auth.effectiveTenantId), { page: 1, page_size: 100 }).catch(() => null))?.data
        ?.members || []
  timer = window.setInterval(() => {
    if (
      docs.value.some((d) => ['uploading', 'parsing', 'extracting', 'linking'].includes(d.extraction_status))
    )
      void reload()
  }, 4000)
})
onUnmounted(() => {
  generation++
  clearInterval(timer)
})
</script>
<template>
  <div class="archive" @dragover.prevent @drop.prevent="upload($event.dataTransfer?.files || null)">
    <aside>
      <h2>{{ t('smartArchive.title') }}</h2>
      <button
        v-for="n in nav"
        :key="n[0]"
        :class="{ active: tab === n[0] && dir === '*' }"
        @click="n[0] === 'ask' ? ask() : go(n[0])"
      >
        <t-icon :name="n[1]" />{{ n[2] }}<b v-if="n[0] === 'review'">{{ review.length }}</b
        ><b v-if="n[0] === 'tasks'">{{ candidates.length }}</b>
      </button>
      <header>
        <h4>{{ l('我的文件夹', 'Folders') }}</h4>
        <button v-if="canWrite(target)" @click="createFolder">＋</button>
      </header>
      <button :class="{ active: dir === '' }" @click="go('docs', '')">
        {{ l('默认文件夹', 'Default folder') }}
      </button>
      <div v-for="f in folders" :key="f.id" class="folder">
        <button :class="{ active: dir === f.id }" @click="go('docs', f.id)">
          {{ api.folderPath(f, folders) }}
        </button>
        <button v-if="admin" :title="l('成员权限', 'Member access')" @click="configure(f)">⚙</button>
      </div>
    </aside>
    <main>
      <header>
        <h2>{{ folders.find((f) => f.id === dir)?.name || nav.find((n) => n[0] === tab)?.[2] }}</h2>
        <button @click="reload">{{ l('刷新', 'Refresh') }}</button>
        <template v-if="canWrite(target) && ['docs', 'home', 'review'].includes(tab)">
          <select v-model="uploadType">
            <option value="">{{ l('自动识别', 'Auto detect') }}</option>
            <option v-for="v in templates" :key="v.id" :value="v.id">{{ v.name }} v{{ v.version }}</option>
          </select>
          <input ref="files" hidden type="file" multiple @change="upload(files?.files || null)" />
          <input
            ref="directory"
            hidden
            type="file"
            webkitdirectory
            multiple
            @change="upload(directory?.files || null)"
          />
          <button :disabled="importing" @click="directory?.click()">
            {{ l('导入目录', 'Import folder') }}
          </button>
          <button class="primary" :disabled="importing" @click="files?.click()">
            ＋ {{ l('导入文件', 'Import files') }}
          </button>
        </template>
      </header>
      <details v-if="jobs.length" :open="importing">
        <summary>{{ l('导入进度', 'Imports') }} · {{ jobs.length }}</summary>
        <p v-for="(j, i) in jobs" :key="i">{{ j.file.name }} · {{ j.state }}</p>
        <button
          v-if="jobs.some((j) => j.failed)"
          @click="upload(jobs.filter((j) => j.failed).map((j) => j.file))"
        >
          {{ l('重试失败项', 'Retry failed') }}
        </button>
      </details>
      <section v-if="permissions">
        <h3>{{ l('成员权限', 'Folder permissions') }}</h3>
        <p>
          {{
            l(
              '未指定成员时继承上级权限。指定后仅所选成员及当前管理员可见，仍受上级限制。',
              'Empty selection inherits access. Otherwise only selected members and you retain access within parent permissions.',
            )
          }}
        </p>
        <label v-for="m in members" :key="m.user_id"
          >{{ m.username || m.email }}
          <select v-model="grants[m.user_id]">
            <option value="">—</option>
            <option value="view">{{ l('查看', 'View') }}</option>
            <option value="edit">{{ l('编辑', 'Edit') }}</option>
          </select>
        </label>
        <button @click="saveAccess">{{ l('保存权限', 'Save access') }}</button>
      </section>
      <template v-if="tab === 'home'">
        <form
          class="query"
          @submit.prevent="() => { ask(); send() }"
        >
          <input
            v-model="question"
            :placeholder="l('在授权档案中提问…', 'Ask about accessible records…')"
          /><button class="primary">{{ l('提问', 'Ask') }}</button>
        </form>
        <div class="metrics">
          <button
            @click="() => { go('tasks'); dueFilter = 'soon' }"
          >
            {{ l('30 天内到期', 'Due in 30 days') }}<strong>{{ due(false).length }}</strong>
          </button>
          <button
            @click="() => { go('tasks'); dueFilter = 'past' }"
          >
            {{ l('已逾期', 'Overdue') }}<strong>{{ due(true).length }}</strong>
          </button>
          <button @click="go('review')">
            {{ l('待复核', 'Review') }}<strong>{{ review.length }}</strong>
          </button>
        </div>
        <h3>{{ l('最近导入', 'Recently imported') }}</h3>
        <button
          class="record"
          v-for="d in [...docs].sort((x, y) => y.created_at.localeCompare(x.created_at)).slice(0, 8)"
          :key="d.id"
          @click="open(d)"
        >
          {{ d.title }}<small>{{ typeName(d) }} · {{ cell(d, 'extraction_status') }}</small>
        </button>
        <p v-if="!docs.length">
          {{ l('拖入文件开始建档，或选择导入目录。', 'Drop files here or import a directory.') }}
        </p>
        <h3>{{ l('最近访问', 'Recently viewed') }}</h3>
        <button class="record" v-for="id in recent" :key="id" @click="open(docs.find((d) => d.id === id))">
          {{ docs.find((d) => d.id === id)?.title }}
        </button>
      </template>
      <template v-else-if="tab === 'ask'">
        <p>{{ l('本次查询范围', 'Selected sources') }} · {{ sources.length }}</p>
        <form class="query" @submit.prevent="send">
          <input v-model="question" :placeholder="l('输入问题', 'Ask a question')" /><button
            class="primary"
            :disabled="asking || !sources.length"
          >
            {{ asking ? '…' : l('提问', 'Ask') }}
          </button>
        </form>
        <pre>{{ reply }}</pre>
        <button class="record" v-for="(d, i) in sources" :key="d.id" @click="open(d)">
          [{{ i + 1 }}] {{ d.title }}
        </button>
      </template>
      <Settings v-else-if="tab === 'settings' && admin" :templates="templates" @reload="reload" />
      <template v-else-if="tab === 'parties'">
        <details v-for="p in parties" :key="p.id">
          <summary>{{ p.name }} · {{ p.roles }}</summary>
          <div class="tools" v-if="edit">
            <input
              v-model="p.roles"
              :placeholder="l('客户、供应商、合作伙伴', 'Customer, supplier, partner')"
            />
            <button @click="act(() => a.updateArchiveCustomer(p.id, { roles: p.roles }))">
              {{ l('保存身份', 'Save roles') }}
            </button>
          </div>
          <button
            class="record"
            v-for="d in docs.filter((d) => d.customer_id === p.id)"
            :key="d.id"
            @click="open(d)"
          >
            {{ d.title }} · {{ typeName(d) }}
          </button>
        </details>
        <p v-if="!parties.length">{{ l('暂无往来单位', 'No organizations') }}</p>
      </template>
      <template v-else-if="tab === 'tasks'">
        <h3>{{ l('待确认事项', 'Confirm reminders') }}</h3>
        <div class="tools" v-for="c in candidates" :key="c.id">
          <button @click="open(docs.find((d) => d.id === c.document_id))">
            {{ c.title }} · {{ c.document_title }}
          </button>
          {{ new Date(c.event_at).toLocaleDateString() }}
          <input
            v-model.number="c.suggested_offset_days"
            type="number"
            min="0"
            max="3650"
            :title="l('提前天数', 'Days before')"
          />
          <select v-if="members.length" v-model="c.assignee_id">
            <option v-for="m in members" :key="m.user_id" :value="m.user_id">{{ m.username }}</option>
          </select>
          <button
            v-if="edit"
            :disabled="busy || c.needs_review"
            @click="
              act(() =>
                a.createArchiveReminderFromCandidate(c.id, {
                  offset_days: c.suggested_offset_days,
                  time: '09:00',
                  assignee_id: c.assignee_id,
                }),
              )
            "
          >
            {{ c.needs_review ? l('请先复核', 'Review first') : l('确认并启用', 'Confirm and enable') }}
          </button>
          <button v-if="edit" @click="act(() => a.bulkIgnoreArchiveReminderCandidates([c.id]))">
            {{ l('忽略', 'Ignore') }}
          </button>
        </div>
        <h3>
          {{ l('提醒', 'Reminders') }}
          <button v-if="dueFilter" @click="dueFilter = ''">{{ l('查看全部', 'View all') }}</button>
        </h3>
        <div class="tools" v-for="r in dueFilter ? due(dueFilter === 'past') : reminders" :key="r.id">
          <button @click="open(docs.find((d) => d.id === r.document_id))">{{ r.title }}</button>
          {{ r.due_at ? new Date(r.due_at).toLocaleString() : '' }} · {{ r.status }}
          <button
            v-if="edit && ['draft', 'active', 'snoozed'].includes(r.status)"
            @click="
              act(() =>
                a.updateArchiveReminder(r.id, { status: r.status === 'draft' ? 'active' : 'handled' }),
              )
            "
          >
            {{ r.status === 'draft' ? l('启用', 'Enable') : l('完成', 'Done') }}
          </button>
        </div>
        <h3>{{ l('站内通知', 'Notifications') }}</h3>
        <button
          class="record"
          v-for="n in notices"
          :key="n.id"
          @click="() => { act(() => a.markArchiveNotificationRead(n.id)); open(docs.find((d) => d.id === reminders.find((r) => r.id === n.reminder_id)?.document_id)) }"
        >
          {{ n.read_at ? '' : '● ' }}{{ n.title }} · {{ n.body }}
        </button>
      </template>
      <template v-else>
        <div class="tools">
          <input
            data-testid="archive-search"
            v-model="term"
            @keyup.enter="search"
            type="search"
            :placeholder="l('名称、单位、标签、字段', 'Name, organization, tags, fields')"
          />
          <select v-model="kind">
            <option value="">{{ l('全部类型', 'All types') }}</option>
            <option v-for="k in typeNames" :key="k">{{ k }}</option>
          </select>
          <input v-model="business" :placeholder="l('业务状态', 'Business status')" />
          <button @click="saveView">{{ l('保存视图', 'Save view') }}</button>
          <select v-model="view" @change="applyView">
            <option value="">{{ l('视图', 'Views') }}</option>
            <option v-for="(_, k) in views" :key="k">{{ k }}</option>
          </select>
          <button v-if="tab === 'docs'" @click="ask()">
            {{ l('范围问答', 'Ask selection') }} · {{ selected.length || rows.length }}
          </button>
        </div>
        <details>
          <summary>{{ l('隐藏列', 'Hide columns') }}</summary>
          <label v-for="k in columns" :key="k"
            ><input type="checkbox" v-model="hidden" :value="k" />{{ labels[k] || k }}</label
          >
        </details>
        <div v-if="selected.length && edit" class="tools">
          {{ selected.length }}
          <button v-if="tab === 'review'" @click="bulk('review')">
            {{ l('确认复核', 'Confirm review') }}
          </button>
          <template v-if="['review', 'docs'].includes(tab)">
            <button @click="bulk('retry')">{{ l('重新提取', 'Re-extract') }}</button>
            <button data-testid="archive-bulk-archive" @click="bulk('archive')">
              {{ l('归档', 'Archive') }}
            </button>
          </template>
          <button v-if="admin && ['trash', 'archived'].includes(tab)" @click="bulk('restore')">
            {{ l('恢复', 'Restore') }}
          </button>
          <button v-if="admin" @click="bulk(tab === 'trash' ? 'purge' : 'delete')">
            {{ tab === 'trash' ? l('永久删除', 'Purge') : l('移入回收站', 'Move to trash') }}
          </button>
        </div>
        <div class="grid">
          <table>
            <thead>
              <tr>
                <th>
                  <input
                    data-testid="archive-select-all"
                    type="checkbox"
                    :checked="!!rows.length && rows.length === selected.length"
                    @change="selected = selected.length === rows.length ? [] : rows.map((d) => d.id)"
                  />
                </th>
                <th>{{ l('档案名称', 'Record') }}</th>
                <th v-for="k in columns.filter((k) => !hidden.includes(k))" :key="k">
                  <button
                    @click="() => { desc = k === sort ? !desc : false; sort = k }"
                  >
                    {{ labels[k] || k }}{{ sort === k ? (desc ? ' ↓' : ' ↑') : '' }}
                  </button>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="d in rows" :key="d.id">
                <td><input type="checkbox" v-model="selected" :value="d.id" /></td>
                <td>
                  <button :data-testid="`archive-row-${d.id}`" @click="open(d)">{{ d.title }}</button>
                </td>
                <td v-for="k in columns.filter((k) => !hidden.includes(k))" :key="k" :title="cell(d, k)">
                  {{ cell(d, k) || '—' }}
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="!rows.length">{{ l('没有符合条件的档案', 'No matching records') }}</p>
        </div>
      </template>
    </main>
    <Detail
      v-if="detail"
      :key="detail.id"
      :doc="detail"
      :docs="docs"
      :templates="templates"
      :reminders="reminders"
      :editable="canWrite(detail.folder_id) && !detail.trashed_at"
      @reload="reload"
      @close="detail = undefined"
      @open="open"
      @ask="ask"
    />
  </div>
</template>
<style lang="less">
.archive {
  --line: var(--td-component-stroke);
  --bg: var(--td-bg-color-container);
  --muted: var(--td-text-color-secondary);
  --accent: var(--td-brand-color);
  position: relative;
  display: flex;
  width: 100%;
  height: 100%;
  overflow: hidden;
  color: var(--td-text-color-primary);
  background: var(--bg);
  font-size: 14px;
  aside {
    width: 200px;
    flex: none;
    border-right: 1px solid var(--line);
    padding: 20px 12px;
    overflow: auto;
    background: var(--td-bg-color-container-hover);
  }
  main,
  .panes section {
    flex: 1;
    min-width: 0;
    overflow: auto;
    padding: 24px;
  }
  h2 {
    font-size: 19px;
    line-height: 28px;
    flex: 1;
    margin: 0 0 12px;
  }
  h3 {
    font-size: 15px;
    margin: 22px 0 12px;
  }
  h4 {
    color: var(--muted);
    margin: 18px 0;
  }
  p,
  small {
    color: var(--muted);
    line-height: 1.7;
  }
  pre {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    line-height: 1.8;
    font: inherit;
    line-height: 1.8;
  }
  header,
  .tools,
  .folder,
  .query,
  .models {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    margin-bottom: 12px;
  }
  header h4 {
    flex: 1;
  }
  .models label {
    width: 230px;
  }
  .query input {
    flex: 1;
    min-width: 120px;
  }
  .query {
    margin: 18px 0;
  }
  button,
  input:not([type='checkbox']),
  select,
  textarea {
    font: inherit;
    color: inherit;
    background: var(--bg);
    border: 1px solid var(--line);
    padding: 7px 10px;
    border-radius: 6px;
    max-width: 100%;
  }
  input[type='number'] {
    width: 100px;
  }
  textarea {
    width: 100%;
    margin: 10px 0;
  }
  label {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    margin: 5px;
  }
  button {
    cursor: pointer;
    overflow-wrap: anywhere;
    &:hover,
    &.active {
      background: var(--td-brand-color-light);
      color: var(--accent);
    }
    &:disabled {
      opacity: 0.5;
      cursor: default;
    }
    &.primary {
      background: var(--accent);
      color: white;
    }
  }
  aside button,
  .record,
  th button,
  td button {
    display: flex;
    align-items: center;
    text-align: left;
    gap: 9px;
    border: none;
    background: transparent;
  }
  aside > button,
  .record {
    width: 100%;
    padding: 10px;
  }
  aside b,
  .record small {
    margin-left: auto;
  }
  .folder {
    flex-wrap: nowrap;
    margin: 0;
  }
  .folder button:first-child {
    flex: 1;
  }
  .metrics {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 14px;
  }
  .metrics button {
    text-align: left;
    padding: 18px;
  }
  .metrics strong {
    display: block;
    font-size: 26px;
    margin-top: 10px;
  }
  .grid {
    overflow: auto;
    max-height: calc(100% - 145px);
  }
  table {
    border-collapse: collapse;
    width: 100%;
    white-space: nowrap;
  }
  th,
  td {
    border-bottom: 1px solid var(--line);
    padding: 5px 10px;
    text-align: left;
    max-width: 300px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--td-bg-color-secondarycontainer);
  }
  td button {
    color: var(--accent);
  }
  details {
    padding: 10px 0;
  }
  summary {
    cursor: pointer;
    color: var(--muted);
  }
  .detail {
    position: absolute;
    inset: 0;
    z-index: 4;
    background: var(--bg);
    display: flex;
    flex-direction: column;
  }
  .detail header {
    padding: 16px 22px;
    margin: 0;
    border-bottom: 1px solid var(--line);
  }
  .panes {
    display: flex;
    min-height: 0;
    flex: 1;
  }
  .source {
    background: var(--td-bg-color-page);
  }
  .source iframe,
  .source img {
    width: 100%;
  }
  .source iframe {
    height: 65vh;
  }
  .field {
    display: grid;
    grid-template-columns: 1fr 2fr;
    gap: 6px;
    margin-bottom: 10px;
  }
  .field small {
    grid-column: 1/-1;
    overflow-wrap: anywhere;
  }
  @media (max-width: 900px) {
    aside {
      width: 145px;
    }
    .panes {
      flex-direction: column;
    }
    main {
      padding: 12px;
    }
  }
}
</style>
