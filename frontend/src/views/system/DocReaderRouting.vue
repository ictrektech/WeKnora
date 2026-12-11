<template>
  <div class="routing-panel">
    <t-loading v-if="loading" />
    <t-alert v-else-if="loadError" theme="error" :message="loadError">
      <template #operation>
        <t-button size="small" variant="outline" @click="load">{{ t('common.retry') }}</t-button>
      </template>
    </t-alert>
    <template v-else-if="config">
      <t-radio-group v-if="sharing" :value="activeSection" class="section-switch" theme="button"
        variant="outline" @change="onSectionChange">
        <t-radio-button value="use">{{ t('system.docReaderRouting.useTitle') }}</t-radio-button>
        <t-radio-button value="share">{{ t('system.docReaderRouting.shareTitle') }}</t-radio-button>
      </t-radio-group>

      <section v-if="activeSection === 'use'" class="section-panel">
        <t-alert v-if="actionError" theme="error" :message="actionError" />

        <div v-if="!remoteNodes.length" class="empty-state">
          <template v-if="dirty">
            <h4>{{ t('common.unsavedChanges.title') }}</h4>
            <p>{{ t('system.docReaderRouting.saveBeforePair') }}</p>
          </template>
          <template v-else>
            <h4>{{ t('system.docReaderRouting.emptyTitle') }}</h4>
            <p>{{ t('system.docReaderRouting.firstNodeHint') }}</p>
            <form class="pair-form" @submit.prevent="pair">
              <label class="pair-field">
                <span>{{ t('system.docReaderRouting.pairCode') }}</span>
                <t-textarea v-model="pairingCode" :autosize="{ minRows: 2, maxRows: 4 }" :maxlength="4096"
                  :disabled="busy" spellcheck="false" />
              </label>
              <t-button type="submit" variant="outline" :loading="pairing"
                :disabled="busy || !pairingCode.trim()">
                {{ t('system.docReaderRouting.pairNode') }}
              </t-button>
            </form>
          </template>
        </div>

        <template v-else>
          <div class="policy-row">
            <div class="policy-copy">
              <div class="policy-title">
                <strong>{{ t('system.docReaderRouting.strategy') }}</strong>
                <t-tag size="small" variant="light">
                  {{ t('system.docReaderRouting.pairedCount', { count: remoteNodes.length }) }}
                </t-tag>
                <t-button variant="text" size="small" :loading="probing" :aria-label="t('common.refresh')"
                  @click="probeRemoteNodes">
                  <t-icon v-if="!probing" name="refresh" />
                </t-button>
              </div>
              <p>{{ policyHint }}</p>
            </div>
            <t-radio-group :value="routeMode" :disabled="busy" theme="button" variant="outline"
              @change="onRouteModeChange">
              <t-radio-button v-for="(label, strategy) in computeRoutingLabels" :key="strategy" :value="strategy">
                {{ t(label) }}
              </t-radio-button>
            </t-radio-group>
          </div>

          <ul class="node-list">
            <li v-for="(node, index) in allNodes" :key="node.origin" class="node-item"
              :draggable="canReorderNodes && !busy && allNodes.length > 1 && dragArmedOrigin === node.origin"
              :class="{
                'is-offline': node.origin !== 'local' && statusOf(node.origin) === 'offline',
                'is-disabled': !isNodeEnabled(node),
                'is-dragging': draggingOrigin === node.origin,
                'is-drag-over': dragOverOrigin === node.origin && draggingOrigin !== node.origin,
              }"
              @dragstart="onNodeDragStart(node, $event)"
              @dragover.prevent="onNodeDragOver(node)"
              @drop.prevent="onNodeDrop(node)"
              @dragend="onNodeDragEnd">
              <span v-if="canReorderNodes" class="drag-handle"
                :class="{ 'is-inactive': busy || allNodes.length <= 1 }"
                :title="t('system.docReaderRouting.orderTitle')"
                @mousedown="armDrag(node.origin)"
                @mouseup="disarmDrag"
                @mouseleave="disarmDrag">
                <svg width="12" height="16" viewBox="0 0 12 16" fill="currentColor" aria-hidden="true">
                  <circle cx="3.5" cy="3" r="1.25" />
                  <circle cx="8.5" cy="3" r="1.25" />
                  <circle cx="3.5" cy="8" r="1.25" />
                  <circle cx="8.5" cy="8" r="1.25" />
                  <circle cx="3.5" cy="13" r="1.25" />
                  <circle cx="8.5" cy="13" r="1.25" />
                </svg>
              </span>
              <t-checkbox
                class="node-enable-check"
                :checked="isNodeEnabled(node)"
                :disabled="busy || (isNodeEnabled(node) && enabledNodeCount <= 1)"
                @change="(checked: boolean) => toggleNodeEnabled(node, Boolean(checked))"
              />
              <span class="node-dot" :class="node.origin === 'local' ? 'is-online' : `is-${statusOf(node.origin)}`" />
              <div class="node-main">
                <div class="node-title">
                  <span v-if="canReorderNodes && isNodeEnabled(node)" class="order-badge">
                    #{{ enabledOrderIndex(node) }}
                  </span>
                  <span class="node-address" :title="node.origin">{{ nodeLabel(node) }}</span>
                  <t-tag v-if="node.origin !== 'local'" size="small" variant="light" :theme="statusTheme(node.origin)">
                    {{ statusLabel(node.origin) }}
                  </t-tag>
                  <t-tag v-else size="small" variant="light" theme="success">
                    {{ t('system.docReaderRouting.statusOnline') }}
                  </t-tag>
                </div>
                <div class="node-caps">
                  <span class="cap-tag">{{ t('system.docReaderRouting.documentParsing') }}</span>
                  <t-checkbox v-if="node.origin !== 'local' && nodeSupportsImage(node)"
                    v-model="node.document_processing" class="cap-checkbox"
                    :disabled="busy || !isNodeEnabled(node)">
                    {{ t('system.docReaderRouting.useDocumentProcessing') }}
                  </t-checkbox>
                </div>
                <div v-if="node.origin !== 'local' && nodeTextModels(node).length" class="node-models">
                  <span class="node-models-label">{{ t('system.docReaderRouting.authorizedTextModels') }}:</span>
                  <span v-for="model in nodeTextModels(node)" :key="model.id" class="model-pill">
                    {{ model.display_name || model.name || model.id }}
                  </span>
                </div>
              </div>
              <div class="node-actions">
                <template v-if="canReorderNodes">
                  <t-button size="small" variant="text" shape="square"
                    :title="t('system.docReaderRouting.up')"
                    :aria-label="t('system.docReaderRouting.up')"
                    :disabled="busy || index === 0"
                    @click="moveNode(node, -1)">
                    <template #icon><t-icon name="chevron-up" /></template>
                  </t-button>
                  <t-button size="small" variant="text" shape="square"
                    :title="t('system.docReaderRouting.down')"
                    :aria-label="t('system.docReaderRouting.down')"
                    :disabled="busy || index === allNodes.length - 1"
                    @click="moveNode(node, 1)">
                    <template #icon><t-icon name="chevron-down" /></template>
                  </t-button>
                </template>
                <div v-else class="node-weight-control">
                  <span class="node-weight-label">{{ t('system.docReaderRouting.weight') }}</span>
                  <t-input-number v-model="node.weight" :min="1" :max="100" size="small"
                    :disabled="busy || !isNodeEnabled(node)" theme="normal" />
                </div>
                <t-popconfirm v-if="node.origin !== 'local'" :content="t('system.docReaderRouting.removeConfirm')"
                  @confirm="removeNode(node)">
                  <t-button variant="text" theme="danger" size="small" :disabled="busy">
                    {{ t('system.docReaderRouting.remove') }}
                  </t-button>
                </t-popconfirm>
              </div>
            </li>
          </ul>

          <form v-if="pairingOpen" class="pair-form pair-form--inline" @submit.prevent="pair">
            <label class="pair-field">
              <span>{{ t('system.docReaderRouting.pairCode') }}</span>
              <t-textarea v-model="pairingCode" :autosize="{ minRows: 2, maxRows: 4 }" :maxlength="4096"
                :disabled="busy" spellcheck="false" />
            </label>
            <div class="pair-actions">
              <t-button type="submit" variant="outline" :loading="pairing"
                :disabled="busy || !pairingCode.trim()">
                {{ t('system.docReaderRouting.pairNode') }}
              </t-button>
              <t-button variant="text" :disabled="busy" @click="pairingOpen = false">
                {{ t('common.cancel') }}
              </t-button>
            </div>
          </form>
          <t-button v-else variant="text" :disabled="busy || dirty || remoteNodes.length >= maxRemoteNodes"
            :title="dirty ? t('system.docReaderRouting.saveBeforePair') : ''" @click="openPairing">
            <template #icon><t-icon name="add" /></template>
            {{ t('system.docReaderRouting.addNode') }}
          </t-button>
        </template>

        <section class="text-defaults-block">
          <div class="text-defaults-head">
            <h4>{{ t('system.docReaderRouting.globalTextDefaultsTitle') }}</h4>
            <p>{{ t('system.docReaderRouting.globalTextDefaultsDescription') }}</p>
          </div>
          <p v-if="loadingComputeText" class="muted">
            {{ t('system.globalSettings.loading') }}
          </p>
          <p v-else-if="!computeTextNodes.length && !config.text_defaults?.summary && !config.text_defaults?.question"
            class="muted">
            {{ t('system.docReaderRouting.noComputeModels') }}
          </p>
          <ComputeTextRouteSelector
            :model-value="config.text_defaults?.summary || null"
            :compute-nodes="computeTextNodes"
            :label="t('system.docReaderRouting.summaryDefaultLabel')"
            :description="t('system.docReaderRouting.summaryDefaultDescription')"
            :placeholder="t('system.docReaderRouting.computeModelPlaceholder')"
            @update:model-value="(value) => setGlobalTextDefault('summary', value)"
          />
          <ComputeTextRouteSelector
            :model-value="config.text_defaults?.question || null"
            :compute-nodes="computeTextNodes"
            :label="t('system.docReaderRouting.questionDefaultLabel')"
            :description="t('system.docReaderRouting.questionDefaultDescription')"
            :placeholder="t('system.docReaderRouting.computeModelPlaceholder')"
            @update:model-value="(value) => setGlobalTextDefault('question', value)"
          />
        </section>

        <div v-if="dirty" class="save-bar">
          <span class="dirty-hint">{{ t('common.unsavedChanges.title') }}</span>
          <t-button variant="text" :disabled="busy" @click="discardRouting">
            {{ t('common.unsavedChanges.discard') }}
          </t-button>
          <t-button :loading="saving" :disabled="busy" @click="saveRouting">
            {{ t('system.docReaderRouting.save') }}
          </t-button>
        </div>
      </section>

      <section v-else-if="activeSection === 'share' && sharing && sharingDraft" class="section-panel">
        <p class="section-lead">{{ t('system.docReaderRouting.shareDescription') }}</p>

        <t-alert v-if="actionError" theme="error" :message="actionError" />

        <div class="setting-row">
          <div class="setting-copy">
            <strong>{{ t('system.docReaderRouting.shareEnabled') }}</strong>
          </div>
          <t-switch v-model="sharingDraft.enabled" :disabled="busy" />
        </div>

        <template v-if="sharingDraft.enabled">
          <section class="capability-block">
            <h4>{{ t('system.docReaderRouting.optionalCapabilities') }}</h4>
            <p v-if="loadingVisionModels || loadingChatModels" class="muted">
              {{ t('system.globalSettings.loading') }}
            </p>
            <div class="capability-setting">
              <div class="setting-copy">
                <strong>{{ t('system.docReaderRouting.useDocumentProcessing') }}</strong>
                <p>{{ t('system.docReaderRouting.imageRecognitionHelp') }}</p>
              </div>
              <div class="capability-control">
                <t-switch v-model="sharingDraft.document_processing"
                  :disabled="busy || !visionModels.length" @change="onDocumentProcessingChange" />
                <t-select v-model="sharingDraft.document_model_id" :options="visionModelOptions"
                  :placeholder="t('system.docReaderRouting.selectVisionModel')"
                  :disabled="busy || !sharingDraft.document_processing" class="model-select" />
                <p v-if="sharingDraft.document_processing && !selectedVisionModelValid" class="muted">
                  {{ visionModels.length ? t('system.docReaderRouting.selectVisionModel') : t('system.docReaderRouting.noVisionModels') }}
                </p>
              </div>
            </div>
            <div class="capability-setting">
              <div class="setting-copy">
                <strong>{{ t('system.docReaderRouting.textInferenceTitle') }}</strong>
                <p>{{ t('system.docReaderRouting.textInferenceDescription') }}</p>
              </div>
              <div class="capability-control">
                <t-switch v-model="sharingDraft.text_inference" :disabled="busy || !chatModels.length"
                  @change="onTextInferenceChange" />
                <t-checkbox-group v-if="chatModels.length" v-model="sharingDraft.text_model_ids"
                  :options="chatModelOptions" :disabled="busy || !sharingDraft.text_inference"
                  class="text-model-group" />
                <p v-else class="muted">{{ t('system.docReaderRouting.noTextModels') }}</p>
                <p v-if="sharingDraft.text_inference && !validTextModelIDs.length" class="muted">
                  {{ t('system.docReaderRouting.selectTextModel') }}
                </p>
              </div>
            </div>
          </section>
        </template>
        <p v-else class="muted">{{ t('system.docReaderRouting.shareCapabilitiesHint') }}</p>
        <p v-if="!sharingDraft.enabled" class="muted">{{ t('system.docReaderRouting.sharePausedHint') }}</p>

        <section class="access-code-block">
          <div class="access-code-head">
            <div>
              <h4>{{ t('system.docReaderRouting.accessCode') }}</h4>
              <p class="muted">{{ t('system.docReaderRouting.pairedCount', { count: sharing.paired_nodes }) }}</p>
            </div>
            <div class="access-code-actions">
              <t-button variant="outline" :loading="issuing" :disabled="!canIssueCode" @click="issueCode">
                {{ t('system.docReaderRouting.generateCode') }}
              </t-button>
              <t-popconfirm v-if="sharing.paired_nodes" :content="t('system.docReaderRouting.revokeConfirm')"
                @confirm="revokeAll">
                <t-button variant="text" theme="danger" :disabled="busy || sharingDirty">
                  {{ t('system.docReaderRouting.revoke') }}
                </t-button>
              </t-popconfirm>
            </div>
          </div>
          <p v-if="sharingDirty" class="muted">{{ t('system.docReaderRouting.codeNeedsSave') }}</p>
          <ul v-if="pairedDevices.length" class="paired-device-list">
            <li v-for="device in pairedDevices" :key="device.id" class="paired-device-item">
              <div class="paired-device-main">
                <div class="paired-device-title">
                  <span class="paired-device-label">{{ pairedDeviceTitle(device) }}</span>
                  <span v-if="device.origin && device.name" class="cap-tag">{{ device.name }}</span>
                </div>
                <p v-if="pairedDeviceMeta(device)" class="muted paired-device-meta">
                  {{ pairedDeviceMeta(device) }}
                </p>
              </div>
              <t-popconfirm :content="t('system.docReaderRouting.disconnectDeviceConfirm')"
                @confirm="revokeDevice(device)">
                <t-button variant="text" theme="danger" size="small"
                  :loading="revokingDeviceId === device.id" :disabled="busy || sharingDirty">
                  {{ t('system.docReaderRouting.disconnectDevice') }}
                </t-button>
              </t-popconfirm>
            </li>
          </ul>
          <div v-if="issued" class="issued-code">
            <p>{{ t('system.docReaderRouting.validUntil', { time: new Date(issued.expires_at).toLocaleTimeString() }) }}</p>
            <t-textarea :value="issued.code" readonly :autosize="{ minRows: 2, maxRows: 4 }" spellcheck="false" />
            <t-button variant="outline" :disabled="busy" @click="copyCode">
              {{ t('system.docReaderRouting.copyCode') }}
            </t-button>
          </div>
        </section>

        <div v-if="sharingDirty" class="save-bar">
          <span class="dirty-hint">{{ t('common.unsavedChanges.title') }}</span>
          <t-button variant="text" :disabled="busy" @click="discardSharing">
            {{ t('common.unsavedChanges.discard') }}
          </t-button>
          <t-button :loading="savingSharing" :disabled="busy || !canSaveSharing" @click="saveSharing">
            {{ t('system.docReaderRouting.saveSharing') }}
          </t-button>
        </div>
      </section>
    </template>
    <p v-else>{{ t('system.docReaderRouting.unavailable') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { del, get, post, put } from '@/utils/request'
import { listModels, type ModelConfig } from '@/api/model'
import ComputeTextRouteSelector from '@/components/ComputeTextRouteSelector.vue'
import { computeRoutingLabels, type ComputeRoutingStrategy } from '@/types/computeRouting'
import {
  listComputeTextModels,
  type ComputeTextDefaults,
  type ComputeTextNodeModels,
  type ComputeTextRouteConfig,
} from '@/api/system/computeText'

interface TextModelInfo {
  id: string
  name: string
  display_name?: string
  context_window?: number
}

interface ComputeNodeConfig {
  origin: string
  enabled?: boolean
  weight: number
  fingerprint?: string
  document_processing?: boolean
  text_models?: TextModelInfo[]
}

interface RoutingConfig {
  revision: number
  enabled: boolean
  strategy: ComputeRoutingStrategy
  nodes: ComputeNodeConfig[]
  text_defaults?: ComputeTextDefaults | null
}

interface ProbeResult {
  origin: string
  version: string
  engines: { Name: string; Available: boolean }[]
  capabilities?: string[]
  text_models?: TextModelInfo[]
}

interface PairedDevice {
  id: string
  origin?: string
  name?: string
  remote_addr?: string
  paired_at?: string
  last_seen_at?: string
  legacy?: boolean
}

interface Sharing {
  enabled: boolean
  paired_nodes: number
  paired_devices?: PairedDevice[]
  document_processing?: boolean
  document_model_id?: string
  text_inference?: boolean
  text_model_ids?: string[]
}

interface SharingDraft {
  enabled: boolean
  document_processing: boolean
  document_model_id: string
  text_inference: boolean
  text_model_ids: string[]
}

type SharingUpdate = {
  enabled?: boolean
  revoke?: boolean
  document_processing?: boolean
  document_model_id?: string
  text_inference?: boolean
  text_model_ids?: string[]
}

interface PairingCode {
  code: string
  expires_at: string
}

type NodeStatus = 'checking' | 'online' | 'offline'

const maxRemoteNodes = 16
const sharingEndpoint = '/api/v1/system/admin/docreader-sharing'
const endpoint = '/api/v1/system/admin/docreader-routing'
const { t } = useI18n()

const config = ref<RoutingConfig>()
const saved = ref<RoutingConfig>()
const loading = ref(false)
const probing = ref(false)
const saving = ref(false)
const pairing = ref(false)
const savingSharing = ref(false)
const issuing = ref(false)
const revoking = ref(false)
const revokingDeviceId = ref('')
const loadingVisionModels = ref(false)
const loadingChatModels = ref(false)
const busy = computed(() => loading.value || saving.value || pairing.value || savingSharing.value ||
  issuing.value || revoking.value || Boolean(revokingDeviceId.value) ||
  loadingVisionModels.value || loadingChatModels.value || loadingComputeText.value)
const loadError = ref('')
const actionError = ref('')
const activeSection = ref<'use' | 'share'>('use')
const pairingCode = ref('')
const pairingOpen = ref(false)
const dragArmedOrigin = ref('')
const draggingOrigin = ref('')
const dragOverOrigin = ref('')
const computeTextNodes = ref<ComputeTextNodeModels[]>([])
const loadingComputeText = ref(false)
const nodeStatus = ref<Record<string, NodeStatus>>({})
const probeInfo = ref<Record<string, ProbeResult>>({})
const sharing = ref<Sharing>()
const sharingDraft = ref<SharingDraft>()
const sharingSaved = ref<SharingDraft>()
const visionModels = ref<ModelConfig[]>([])
const chatModels = ref<ModelConfig[]>([])
const issued = ref<PairingCode>()

const allNodes = computed(() => config.value?.nodes ?? [])
const remoteNodes = computed(() => allNodes.value.filter(node => node.origin !== 'local'))
const enabledNodeCount = computed(() => allNodes.value.filter(isNodeEnabled).length)
const routeMode = computed(() => config.value?.strategy ?? 'order')
const canReorderNodes = computed(() => routeMode.value !== 'weight')
const policyHint = computed(() => {
  if (routeMode.value === 'rotate') return t('system.docReaderRouting.rotateHint')
  if (routeMode.value === 'weight') return t('system.docReaderRouting.weightedHint')
  return t('system.docReaderRouting.orderHint')
})
const dirty = computed(() => Boolean(config.value && saved.value &&
  JSON.stringify(config.value) !== JSON.stringify(saved.value)))
const sharingDirty = computed(() => Boolean(sharingDraft.value && sharingSaved.value &&
  JSON.stringify(sharingDraft.value) !== JSON.stringify(sharingSaved.value)))
const selectedVisionModelValid = computed(() => Boolean(sharingDraft.value?.document_model_id &&
  visionModels.value.some(model => model.id === sharingDraft.value?.document_model_id)))
const validTextModelIDs = computed(() => (sharingDraft.value?.text_model_ids ?? [])
  .filter(id => chatModels.value.some(model => model.id === id)))
const canSaveSharing = computed(() => {
  const draft = sharingDraft.value
  if (!draft) return false
  if (!draft.enabled) return true
  if (draft.document_processing && !selectedVisionModelValid.value) return false
  if (draft.text_inference && !validTextModelIDs.value.length) return false
  return true
})
const canIssueCode = computed(() => Boolean(sharing.value?.enabled && !sharingDirty.value && !busy.value))
const pairedDevices = computed(() => sharing.value?.paired_devices ?? [])
const visionModelOptions = computed(() => {
  const options: Array<{ label: string; value: string; disabled?: boolean }> = visionModels.value
    .filter(model => model.id)
    .map(model => ({ label: model.display_name || model.name, value: model.id as string }))
  const selected = sharingDraft.value?.document_model_id
  if (selected && !options.some(option => option.value === selected)) {
    options.unshift({ label: selected, value: selected, disabled: true })
  }
  return options
})
const chatModelOptions = computed(() => {
  const options = chatModels.value
    .filter(model => model.id)
    .map(model => ({ label: model.display_name || model.name, value: model.id as string }))
  for (const id of sharingDraft.value?.text_model_ids ?? []) {
    if (!options.some(option => option.value === id)) options.push({ label: id, value: id })
  }
  return options
})

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function isNodeEnabled(node: ComputeNodeConfig) {
  return node.enabled !== false
}

function syncTopLevelEnabled(value: RoutingConfig) {
  value.enabled = value.nodes.some(node => node.origin !== 'local' && isNodeEnabled(node))
}

function normalizeRoutingConfig(value: RoutingConfig): RoutingConfig {
  const next = clone(value)
  if (!next.text_defaults || typeof next.text_defaults !== 'object') {
    next.text_defaults = {}
  }
  const remotes = next.nodes.filter(node => node.origin !== 'local')
  if (!remotes.length) {
    next.nodes = []
    next.enabled = false
    next.text_defaults = {}
    return next
  }
  const hasExplicitNodeEnabled = next.nodes.some(node => typeof node.enabled === 'boolean')
  const legacyLocalOnly = !next.enabled && !hasExplicitNodeEnabled
  const normalizedNodes = next.nodes.map(node => ({
    ...node,
    enabled: typeof node.enabled === 'boolean'
      ? node.enabled
      : (node.origin === 'local' ? true : !legacyLocalOnly),
  }))
  if (!normalizedNodes.some(node => node.origin === 'local')) {
    normalizedNodes.push({ origin: 'local', enabled: true, weight: 1 })
  }
  next.nodes = normalizedNodes
  syncTopLevelEnabled(next)
  return next
}

function setRoutingConfig(value?: RoutingConfig) {
  const next = value ? normalizeRoutingConfig(value) : undefined
  config.value = next
  saved.value = next ? clone(next) : undefined
}

async function loadComputeTextCatalog() {
  loadingComputeText.value = true
  try {
    const result = await listComputeTextModels()
    computeTextNodes.value = result.nodes || []
  } catch {
    computeTextNodes.value = []
  } finally {
    loadingComputeText.value = false
  }
}

function setGlobalTextDefault(
  purpose: 'summary' | 'question',
  value: ComputeTextRouteConfig | null,
) {
  if (!config.value) return
  if (!config.value.text_defaults || typeof config.value.text_defaults !== 'object') {
    config.value.text_defaults = {}
  }
  const route = value?.targets?.length
    ? { ...value, mode: 'custom' as const }
    : null
  config.value.text_defaults[purpose] = route
}

function clearNodeFromTextDefaults(origin: string) {
  const defaults = config.value?.text_defaults
  if (!defaults) return
  for (const purpose of ['summary', 'question'] as const) {
    const route = defaults[purpose]
    if (!route?.targets?.length) continue
    const targets = route.targets.filter(target => target.node_origin !== origin)
    if (targets.length === route.targets.length) continue
    defaults[purpose] = targets.length
      ? { ...route, mode: 'custom' as const, targets }
      : null
  }
}

function toSharingDraft(value: Sharing): SharingDraft {
  return {
    enabled: value.enabled,
    document_processing: Boolean(value.document_processing),
    document_model_id: value.document_model_id || '',
    text_inference: Boolean(value.text_inference),
    text_model_ids: [...(value.text_model_ids || [])],
  }
}

function setSharing(value?: Sharing) {
  sharing.value = value
  if (!value) {
    sharingDraft.value = undefined
    sharingSaved.value = undefined
    return
  }
  const draft = toSharingDraft(value)
  sharingDraft.value = clone(draft)
  sharingSaved.value = clone(draft)
}

function describeError(error: unknown) {
  if (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string') {
    return error.message
  }
  return t('system.docReaderRouting.error')
}

function describeRoutingError(error: unknown) {
  if (error && typeof error === 'object' && '$httpStatus' in error && error.$httpStatus === 409) {
    return t('system.docReaderRouting.conflict')
  }
  return describeError(error)
}

function onSectionChange(value: string | number | boolean) {
  if (value !== 'use' && value !== 'share') return
  if (value === 'share' && !sharing.value) return
  activeSection.value = value
  actionError.value = ''
}

function nodeLabel(node: ComputeNodeConfig) {
  if (node.origin === 'local') {
    return t('system.docReaderRouting.local')
  }
  try {
    return new URL(node.origin).host
  } catch {
    return node.origin
  }
}

function formatDeviceTime(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString()
}

function pairedDeviceTitle(device: PairedDevice) {
  if (device.origin) {
    try {
      return new URL(device.origin).host
    } catch {
      return device.origin
    }
  }
  if (device.name) return device.name
  if (device.remote_addr) return device.remote_addr
  return t('system.docReaderRouting.legacyDevice')
}

function pairedDeviceMeta(device: PairedDevice) {
  const parts: string[] = []
  const title = pairedDeviceTitle(device)
  if (device.remote_addr && !title.includes(device.remote_addr)) {
    parts.push(`IP ${device.remote_addr}`)
  }
  const pairedAt = formatDeviceTime(device.paired_at)
  if (pairedAt) {
    parts.push(t('system.docReaderRouting.devicePairedAt', { time: pairedAt }))
  }
  const lastSeenAt = formatDeviceTime(device.last_seen_at)
  if (lastSeenAt && lastSeenAt !== pairedAt) {
    parts.push(t('system.docReaderRouting.deviceLastSeenAt', { time: lastSeenAt }))
  }
  if (device.legacy && parts.length === 0) {
    parts.push(device.id)
  }
  return parts.join(' · ')
}

function statusOf(origin: string): NodeStatus {
  return nodeStatus.value[origin] || 'checking'
}

function statusLabel(origin: string) {
  const status = statusOf(origin)
  if (status === 'online') return t('system.docReaderRouting.statusOnline')
  if (status === 'offline') return t('system.docReaderRouting.statusOffline')
  return t('system.docReaderRouting.statusChecking')
}

function statusTheme(origin: string) {
  const status = statusOf(origin)
  if (status === 'online') return 'success'
  if (status === 'offline') return 'danger'
  return 'default'
}

function nodeSupportsImage(node: ComputeNodeConfig) {
  const capabilities = probeInfo.value[node.origin]?.capabilities
  if (capabilities) {
    return capabilities.includes('document_processing') || Boolean(node.document_processing)
  }
  return Boolean(node.document_processing)
}

function nodeTextModels(node: ComputeNodeConfig) {
  return probeInfo.value[node.origin]?.text_models ?? node.text_models ?? []
}

function toggleNodeEnabled(node: ComputeNodeConfig, checked: boolean) {
  if (!config.value) return
  if (!checked && enabledNodeCount.value <= 1) return
  node.enabled = checked
  syncTopLevelEnabled(config.value)
}

function onRouteModeChange(value: string | number | boolean) {
  if (!config.value || (value !== 'order' && value !== 'rotate' && value !== 'weight')) return
  config.value.strategy = value
}

async function probeRemoteNodes() {
  if (probing.value) return
  const nodes = remoteNodes.value.slice()
  if (!nodes.length) return
  probing.value = true
  const checking = { ...nodeStatus.value }
  for (const node of nodes) checking[node.origin] = 'checking'
  nodeStatus.value = checking
  try {
    await Promise.allSettled(nodes.map(async (node) => {
      try {
        const info = await post<ProbeResult>(`${endpoint}/probe`, {
          origin: node.origin,
          weight: node.weight,
          fingerprint: node.fingerprint,
        })
        probeInfo.value = { ...probeInfo.value, [node.origin]: info }
        nodeStatus.value = { ...nodeStatus.value, [node.origin]: 'online' }
      } catch {
        nodeStatus.value = { ...nodeStatus.value, [node.origin]: 'offline' }
      }
    }))
    await loadComputeTextCatalog()
  } finally {
    probing.value = false
  }
}

async function load() {
  loading.value = true
  loadError.value = ''
  actionError.value = ''
  try {
    const [routingResult, sharingResult] = await Promise.allSettled([
      get<{ available?: boolean; config?: RoutingConfig }>(endpoint),
      get<{ available?: boolean; sharing?: Sharing }>(sharingEndpoint),
    ])
    if (routingResult.status === 'rejected') {
      loadError.value = describeError(routingResult.reason)
      return
    }
    if (!routingResult.value.config) {
      loadError.value = t('system.docReaderRouting.unavailable')
      return
    }
    probeInfo.value = {}
    nodeStatus.value = {}
    pairingOpen.value = false
    issued.value = undefined
    setRoutingConfig(routingResult.value.config)
    void loadComputeTextCatalog()
    void probeRemoteNodes()
    if (sharingResult.status === 'fulfilled' && sharingResult.value.sharing) {
      setSharing(sharingResult.value.sharing)
      void loadShareableModels()
    } else {
      setSharing(undefined)
      activeSection.value = 'use'
    }
  } finally {
    loading.value = false
  }
}

async function loadShareableModels() {
  loadingVisionModels.value = true
  loadingChatModels.value = true
  try {
    const all = (await listModels()).filter(model => model.id && model.status === 'active')
    visionModels.value = all.filter(model =>
      model.type === 'VLLM' || (model.type === 'KnowledgeQA' && model.parameters?.supports_vision === true))
    chatModels.value = all.filter(model => model.type === 'KnowledgeQA')
  } catch (error) {
    actionError.value = describeError(error)
  } finally {
    loadingVisionModels.value = false
    loadingChatModels.value = false
  }
}

function openPairing() {
  if (dirty.value) {
    actionError.value = t('system.docReaderRouting.saveBeforePair')
    return
  }
  pairingCode.value = ''
  actionError.value = ''
  pairingOpen.value = true
}

async function pair() {
  const code = pairingCode.value.trim()
  if (busy.value || !config.value || !saved.value || !code) return
  if (dirty.value) {
    actionError.value = t('system.docReaderRouting.saveBeforePair')
    return
  }
  pairing.value = true
  actionError.value = ''
  try {
    const result = await post<{ config: RoutingConfig; node: ProbeResult }>(`${endpoint}/pair`, {
      code,
      revision: saved.value.revision,
      enable_if_empty: true,
      client_origin: window.location.origin,
    })
    setRoutingConfig(result.config)
    void loadComputeTextCatalog()
    probeInfo.value = { ...probeInfo.value, [result.node.origin]: result.node }
    nodeStatus.value = { ...nodeStatus.value, [result.node.origin]: 'online' }
    pairingCode.value = ''
    pairingOpen.value = false
    MessagePlugin.success(t('system.docReaderRouting.pairSuccess', { address: result.node.origin }))
  } catch (error) {
    actionError.value = describeRoutingError(error)
  } finally {
    pairing.value = false
  }
}

function removeNode(node: ComputeNodeConfig) {
  if (!config.value || node.origin === 'local') return
  clearNodeFromTextDefaults(node.origin)
  computeTextNodes.value = computeTextNodes.value.filter(item => item.origin !== node.origin)
  const remaining = config.value.nodes.filter(item => item.origin !== node.origin)
  const hasRemote = remaining.some(item => item.origin !== 'local')
  if (!hasRemote) {
    config.value.nodes = []
    config.value.enabled = false
    config.value.text_defaults = {}
    return
  }
  if (!remaining.some(isNodeEnabled)) {
    const local = remaining.find(item => item.origin === 'local')
    if (local) local.enabled = true
  }
  config.value.nodes = remaining
  syncTopLevelEnabled(config.value)
}

function enabledOrderIndex(node: ComputeNodeConfig) {
  let rank = 0
  for (const item of allNodes.value) {
    if (isNodeEnabled(item)) {
      rank++
      if (item.origin === node.origin) return rank
    }
  }
  return 0
}

function armDrag(origin: string) {
  if (busy.value || allNodes.value.length <= 1) return
  dragArmedOrigin.value = origin
}

function disarmDrag() {
  if (!draggingOrigin.value) {
    dragArmedOrigin.value = ''
  }
}

function onNodeDragStart(node: ComputeNodeConfig, event: DragEvent) {
  if (!canReorderNodes.value || busy.value || dragArmedOrigin.value !== node.origin) {
    event.preventDefault()
    return
  }
  draggingOrigin.value = node.origin
  dragOverOrigin.value = node.origin
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', node.origin)
  }
}

function onNodeDragOver(node: ComputeNodeConfig) {
  if (!draggingOrigin.value || !canReorderNodes.value) return
  dragOverOrigin.value = node.origin
}

function onNodeDrop(targetNode: ComputeNodeConfig) {
  if (!config.value || !canReorderNodes.value || !draggingOrigin.value || draggingOrigin.value === targetNode.origin) {
    onNodeDragEnd()
    return
  }
  const nodes = config.value.nodes.slice()
  const from = nodes.findIndex(item => item.origin === draggingOrigin.value)
  const to = nodes.findIndex(item => item.origin === targetNode.origin)
  if (from >= 0 && to >= 0 && from !== to) {
    const [moved] = nodes.splice(from, 1)
    nodes.splice(to, 0, moved)
    config.value.nodes = nodes
  }
  onNodeDragEnd()
}

function onNodeDragEnd() {
  draggingOrigin.value = ''
  dragOverOrigin.value = ''
  dragArmedOrigin.value = ''
}

function moveNode(node: ComputeNodeConfig, direction: number) {
  if (!config.value) return
  const nodes = config.value.nodes.slice()
  const index = nodes.findIndex(item => item.origin === node.origin)
  const target = index + direction
  if (index < 0 || target < 0 || target >= nodes.length) return
  ;[nodes[index], nodes[target]] = [nodes[target], nodes[index]]
  config.value.nodes = nodes
}

async function saveRouting() {
  if (!config.value || !dirty.value) return
  saving.value = true
  actionError.value = ''
  try {
    const payload = clone(config.value)
    for (const node of payload.nodes) delete node.text_models
    const result = await put<{ config: RoutingConfig }>(endpoint, payload)
    setRoutingConfig(result.config)
    MessagePlugin.success(t('system.docReaderRouting.saved'))
  } catch (error) {
    actionError.value = describeRoutingError(error)
  } finally {
    saving.value = false
  }
}

function discardRouting() {
  if (!saved.value) return
  config.value = clone(saved.value)
  actionError.value = ''
  pairingOpen.value = false
}

function onDocumentProcessingChange(enabled: boolean) {
  if (!enabled || !sharingDraft.value || sharingDraft.value.document_model_id) return
  const first = visionModels.value.find(model => model.id)
  if (first?.id) sharingDraft.value.document_model_id = first.id
}

function onTextInferenceChange(enabled: boolean) {
  if (!enabled || !sharingDraft.value || sharingDraft.value.text_model_ids.length) return
  const first = chatModels.value.find(model => model.id)
  if (first?.id) sharingDraft.value.text_model_ids = [first.id]
}

async function saveSharing() {
  const draft = sharingDraft.value
  if (!draft || !canSaveSharing.value) return
  savingSharing.value = true
  actionError.value = ''
  try {
    const payload: SharingUpdate = { enabled: draft.enabled }
    if (draft.enabled) {
      payload.document_processing = draft.document_processing
      if (draft.document_model_id) payload.document_model_id = draft.document_model_id
      payload.text_inference = draft.text_inference
      payload.text_model_ids = validTextModelIDs.value
    }
    const result = await put<{ sharing: Sharing }>(sharingEndpoint, payload)
    setSharing(result.sharing)
    issued.value = undefined
    MessagePlugin.success(t('system.docReaderRouting.savedSharing'))
  } catch (error) {
    actionError.value = describeError(error)
  } finally {
    savingSharing.value = false
  }
}

function discardSharing() {
  if (!sharingSaved.value) return
  sharingDraft.value = clone(sharingSaved.value)
  actionError.value = ''
}

async function issueCode() {
  if (!canIssueCode.value) return
  issuing.value = true
  actionError.value = ''
  try {
    issued.value = await post<PairingCode>(`${sharingEndpoint}/code`, { origin: window.location.origin })
  } catch (error) {
    issued.value = undefined
    actionError.value = describeError(error)
  } finally {
    issuing.value = false
  }
}

async function copyCode() {
  if (!issued.value) return
  try {
    await navigator.clipboard.writeText(issued.value.code)
    MessagePlugin.success(t('system.docReaderRouting.copied'))
  } catch {
    actionError.value = t('system.docReaderRouting.manualCopy')
  }
}

async function revokeAll() {
  if (!sharing.value?.paired_nodes || sharingDirty.value) return
  revoking.value = true
  actionError.value = ''
  try {
    const result = await put<{ sharing: Sharing }>(sharingEndpoint, { revoke: true })
    setSharing(result.sharing)
    issued.value = undefined
    MessagePlugin.success(t('system.docReaderRouting.revoked'))
  } catch (error) {
    actionError.value = describeError(error)
  } finally {
    revoking.value = false
  }
}

async function revokeDevice(device: PairedDevice) {
  if (!device.id || sharingDirty.value || busy.value) return
  revokingDeviceId.value = device.id
  actionError.value = ''
  try {
    const result = await del<{ sharing: Sharing }>(`${sharingEndpoint}/devices/${encodeURIComponent(device.id)}`)
    setSharing(result.sharing)
    MessagePlugin.success(t('system.docReaderRouting.deviceRevoked'))
  } catch (error) {
    actionError.value = describeError(error)
  } finally {
    revokingDeviceId.value = ''
  }
}

onMounted(load)
</script>

<style scoped lang="less">
.routing-panel { display: grid; gap: 16px; }
.section-switch { align-self: start; }
.section-panel { display: grid; gap: 16px; }
.section-lead { margin: 0; color: var(--td-text-color-secondary); }
.policy-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.empty-state {
  display: grid;
  gap: 12px;
  padding: 20px;
  border: 1px dashed var(--td-component-border);
  border-radius: var(--app-radius-lg);
}
.empty-state h4, .empty-state p { margin: 0; }
.empty-state p { color: var(--td-text-color-secondary); }
.pair-form { display: flex; align-items: flex-end; gap: 12px; flex-wrap: wrap; }
.pair-form--inline { padding: 12px; border: 1px solid var(--td-component-border); border-radius: var(--app-radius-lg); }
.pair-field { flex: 1; min-width: 240px; display: grid; gap: 6px; }
.pair-actions { display: flex; align-items: center; gap: 8px; }
.policy-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.policy-copy strong { display: block; }
.policy-copy p { margin: 4px 0 0; color: var(--td-text-color-secondary); }
.node-list { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
.node-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-lg);
}
.node-item.is-offline { opacity: 0.72; }
.node-item.is-disabled { opacity: 0.58; }
.node-item.is-dragging { opacity: 0.45; }
.node-item.is-drag-over {
  border-color: var(--td-brand-color);
  box-shadow: 0 0 0 1px var(--td-brand-color);
}
.drag-handle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 18px;
  height: 22px;
  margin-top: 1px;
  color: var(--td-text-color-placeholder);
  cursor: grab;
  user-select: none;
}
.drag-handle:hover { color: var(--td-text-color-secondary); }
.drag-handle:active { cursor: grabbing; }
.drag-handle.is-inactive { opacity: 0.35; cursor: default; }
.node-enable-check { flex-shrink: 0; margin-top: 2px; }
.order-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 22px;
  padding: 0 5px;
  border-radius: var(--app-radius-pill);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-xs);
  font-weight: 600;
}
.node-caps { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.cap-checkbox { font-size: var(--app-text-xs); }
.node-models {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.node-models-label {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-xs);
}
.node-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.node-weight-control {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-right: 4px;
}
.node-weight-label {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-xs);
}
.node-weight-control :deep(.t-input-number) { width: 88px; }
.node-dot {
  flex-shrink: 0;
  width: 8px;
  height: 8px;
  margin-top: 6px;
  border-radius: 50%;
  background: var(--td-gray-color-5);
}
.node-dot.is-online { background: var(--td-success-color); }
.node-dot.is-offline { background: var(--td-error-color); }
.node-main { flex: 1; min-width: 0; display: grid; gap: 6px; }
.node-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.node-address { font-weight: 600; overflow-wrap: anywhere; }
.node-caps { display: flex; gap: 6px; flex-wrap: wrap; }
.cap-tag {
  padding: 1px 8px;
  border-radius: var(--app-radius-pill);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-xs);
}
.advanced-block { padding-top: 8px; border-top: 1px solid var(--td-component-border); }
.advanced-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 0;
  border: 0;
  background: transparent;
  color: var(--td-text-color-secondary);
  font: inherit;
  cursor: pointer;
}
.advanced-body { display: grid; gap: 16px; padding-top: 8px; }
.advanced-section { display: grid; gap: 8px; }
.advanced-section h4 { margin: 0; font-size: var(--app-text-sm); }
.order-list { display: grid; gap: 6px; margin: 0; padding: 0; list-style: none; }
.order-row, .weight-row, .capability-row, .model-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.order-label, .model-node { flex: 1; min-width: 160px; overflow-wrap: anywhere; }
.weight-row :deep(.t-input-number) { width: 100px; }
.capability-row { justify-content: space-between; }
.model-pills { display: flex; gap: 6px; flex-wrap: wrap; }
.model-pill {
  padding: 1px 8px;
  border-radius: var(--app-radius-pill);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-xs);
}
.save-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--td-component-border);
}
.dirty-hint { margin-right: auto; color: var(--td-warning-color); font-size: var(--app-text-sm); }
.setting-row, .capability-setting {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.setting-copy strong { display: block; }
.setting-copy p { margin: 4px 0 0; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }
.capability-block { display: grid; gap: 12px; }
.capability-block h4 { margin: 0; font-size: var(--app-text-sm); }
.text-defaults-block {
  display: grid;
  gap: 14px;
  padding: 14px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-lg);
}
.text-defaults-head h4 { margin: 0 0 4px; font-size: var(--app-text-sm); }
.text-defaults-head p { margin: 0; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }
.capability-setting {
  padding: 12px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-lg);
}
.capability-control {
  display: flex;
  min-width: 240px;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
}
.model-select { width: 260px; max-width: 100%; }
.text-model-group { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px 16px; }
.muted { margin: 0; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }
.access-code-block {
  display: grid;
  gap: 12px;
  padding: 12px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-lg);
}
.access-code-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.access-code-head h4 { margin: 0; }
.access-code-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.paired-device-list { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
.paired-device-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
}
.paired-device-main { flex: 1; min-width: 0; display: grid; gap: 4px; }
.paired-device-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.paired-device-label { font-weight: 600; overflow-wrap: anywhere; }
.paired-device-meta { font-size: var(--app-text-xs); overflow-wrap: anywhere; }
.issued-code { display: grid; gap: 8px; }
.issued-code p { margin: 0; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }

@media (max-width: 720px) {
  .capability-setting, .setting-row { flex-direction: column; }
  .capability-control { width: 100%; min-width: 0; align-items: flex-start; }
  .capability-control :deep(.t-switch) { align-self: flex-start; flex-shrink: 0; }
  .model-select { width: 100%; }
  .text-model-group { justify-content: flex-start; }
}
</style>
