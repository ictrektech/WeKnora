<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import ModelSelector from '@/components/ModelSelector.vue'
import { getArchiveSettings, updateArchiveSettings, type ArchiveSettings } from '@/api/smart-archive'
import * as api from './client'
const props = defineProps<{ templates: api.Template[] }>()
const emit = defineEmits(['reload'])
const { locale } = useI18n()
const l = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const settings = ref<ArchiveSettings>()
const models = [
  ['extraction_model_id', 'VLLM', '图像识别', 'OCR'],
  ['text_model_id', 'KnowledgeQA', '分类与提取', 'Extraction'],
  ['assistant_model_id', 'KnowledgeQA', '档案助手', 'Assistant'],
  ['embedding_model_id', 'Embedding', '新建索引', 'New index'],
  ['rerank_model_id', 'Rerank', '重排', 'Reranking'],
] as const
const name = ref('')
const states = ref('')
const fields = ref<api.Field[]>([])
const sample = ref('')
const result = ref('')
const busy = ref(false)
function add() {
  fields.value.push({ name: '', hint: '', kind: 'text', pattern: '', required: false })
}
function load(def: api.Definition, title: string) {
  if (!Array.isArray(def.fields)) throw Error('Invalid template')
  fields.value = def.fields
  states.value = (def.states || []).join(', ')
  name.value = title
}
function select(id: string) {
  const v = props.templates.find((x) => x.id === id)
  if (v) load(JSON.parse(v.definition), v.name)
}
function definition() {
  return {
    fields: fields.value,
    states: states.value
      .split(/[,，]/)
      .map((x) => x.trim())
      .filter(Boolean),
  }
}
async function run(action: string) {
  busy.value = true
  try {
    if (action === 'save') {
      await api.template(name.value, definition())
      emit('reload')
    } else if (action === 'models' && settings.value) {
      await updateArchiveSettings(settings.value)
    } else {
      result.value = (
        await api.assistant(
          action === 'test'
            ? JSON.stringify({ definition: definition(), sample: sample.value })
            : sample.value,
          [],
          action,
        )
      ).data.answer
      if (action === 'template') {
        const v = JSON.parse(result.value)
        load(v, v.name)
      }
      return
    }
    MessagePlugin.success(l('已保存', 'Saved'))
  } catch {
    MessagePlugin.error(l('操作失败，请检查模板和模型配置', 'Check template and model settings'))
  } finally {
    busy.value = false
  }
}
async function samples(event: Event) {
  const files = Array.from((event.target as HTMLInputElement).files || [])
  busy.value = true
  try {
    const parts: string[] = []
    for (const file of files) parts.push((await api.sample(file)).slice(0, Math.floor(18000 / files.length)))
    sample.value = parts.join('\n')
  } catch {
    MessagePlugin.error(l('样本解析失败', 'Sample parsing failed'))
  } finally {
    busy.value = false
  }
}
onMounted(async () => {
  add()
  settings.value = (await getArchiveSettings()).data
})
</script>
<template>
  <section>
    <h3>{{ l('模型配置', 'Models') }}</h3>
    <div v-if="settings" class="models">
      <label v-for="m in models" :key="m[0]"
        >{{ l(m[2], m[3]) }}
        <ModelSelector
          v-model:selected-model-id="settings[m[0]]"
          :model-type="m[1]"
          clearable
          :placeholder="l('工作区默认', 'Workspace default')"
        />
      </label>
    </div>
    <button :disabled="busy" @click="run('models')">{{ l('保存配置', 'Save settings') }}</button>
    <h3>{{ l('档案类型与模板', 'Types and templates') }}</h3>
    <div class="tools">
      <select @change="select(($event.target as HTMLSelectElement).value)">
        <option value="">{{ l('从已有版本复制', 'Copy version') }}</option>
        <option v-for="v in templates" :key="v.id" :value="v.id">{{ v.name }} v{{ v.version }}</option>
      </select>
      <input v-model="name" :placeholder="l('档案类型', 'Document type')" />
      <input v-model="states" :placeholder="l('业务状态，用逗号分隔', 'States separated by commas')" />
    </div>
    <div v-for="(f, index) in fields" :key="index" class="tools">
      <input v-model="f.name" :placeholder="l('字段名', 'Field')" />
      <select v-model="f.kind">
        <option v-for="k in ['text', 'amount', 'date', 'enum', 'table']" :key="k">{{ k }}</option>
      </select>
      <input v-model="f.hint" :placeholder="l('提取说明', 'Instructions')" />
      <input v-model="f.pattern" :placeholder="l('校验正则', 'Validation pattern')" />
      <input
        v-if="f.kind === 'date'"
        v-model.number="f.days"
        type="number"
        min="0"
        :placeholder="l('提前提醒天数', 'Days before')"
      />
      <label><input type="checkbox" v-model="f.required" />{{ l('必填', 'Required') }}</label>
      <button @click="fields.splice(index, 1)">−</button>
    </div>
    <button @click="add">+ {{ l('字段', 'Field') }}</button>
    <h3>{{ l('样本测试', 'Sample test') }}</h3>
    <input
      type="file"
      multiple
      accept=".txt,.csv,.md,.pdf,.doc,.docx,.xls,.xlsx,.jpeg,.jpg,.png,.webp"
      @change="samples"
    />
    <textarea
      v-model="sample"
      rows="5"
      :placeholder="l('粘贴样本原文，或选择文件', 'Paste sample text or choose files')"
    />
    <div class="tools">
      <button :disabled="busy || !sample" @click="run('template')">
        {{ l('AI 生成草稿', 'Generate draft') }}
      </button>
      <button :disabled="busy || !sample" @click="run('test')">{{ l('试提取', 'Test extraction') }}</button>
      <button class="primary" :disabled="busy || !name || !fields.length" @click="run('save')">
        {{ l('保存新版本', 'Save new version') }}
      </button>
    </div>
    <pre>{{ result }}</pre>
  </section>
</template>
