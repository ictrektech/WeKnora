<template>
  <div class="compute-route-binding">
    <div class="compute-route-header">
      <label class="compute-route-label">{{ label }}</label>
      <p class="compute-route-desc">{{ description }}</p>
    </div>

    <t-radio-group :value="mode" theme="button" variant="outline" @change="onModeChange">
      <t-radio-button value="inherit">{{ t('system.docReaderRouting.routeModeInherit') }}</t-radio-button>
      <t-radio-button value="local">{{ t('system.docReaderRouting.routeModeLocal') }}</t-radio-button>
      <t-radio-button value="custom" :disabled="!hasCustomOptions">
        {{ t('system.docReaderRouting.routeModeCustom') }}
      </t-radio-button>
    </t-radio-group>

    <div v-if="mode === 'inherit'" class="compute-route-summary">
      <span>{{ t('system.docReaderRouting.inheritGlobalHint') }}</span>
      <strong>{{ globalDefaultLabel }}</strong>
    </div>
    <div v-else-if="mode === 'local'" class="compute-route-summary">
      {{ t('system.docReaderRouting.localModeHint') }}
    </div>
    <div v-else class="compute-route-custom">
      <ComputeTextRouteSelector
        :model-value="customValue"
        :compute-nodes="computeNodes"
        :label="t('system.docReaderRouting.customRouteTitle')"
        :description="t('system.docReaderRouting.customRouteDescription')"
        :placeholder="placeholder"
        @update:model-value="onCustomRouteChange"
      />
      <p v-if="!hasCustomOptions" class="muted">
        {{ t('system.docReaderRouting.noComputeModels') }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ComputeTextRouteSelector from '@/components/ComputeTextRouteSelector.vue'
import type {
  ComputeTextNodeModels,
  ComputeTextRouteConfig,
  ComputeTextRouteMode,
} from '@/api/system/computeText'

interface Props {
  modelValue?: ComputeTextRouteConfig | null
  computeNodes?: ComputeTextNodeModels[]
  globalDefault?: ComputeTextRouteConfig | null
  label: string
  description: string
  placeholder: string
}

const props = withDefaults(defineProps<Props>(), {
  modelValue: null,
  computeNodes: () => [],
  globalDefault: null,
})

const emit = defineEmits<{
  'update:modelValue': [value: ComputeTextRouteConfig]
}>()

const { t } = useI18n()

const mode = computed<ComputeTextRouteMode>(() => {
  if (props.modelValue?.mode) return props.modelValue.mode
  return props.modelValue?.targets?.length ? 'custom' : 'inherit'
})

const customValue = computed<ComputeTextRouteConfig | null>(() => {
  if (mode.value !== 'custom') return null
  return props.modelValue || null
})

const hasCustomOptions = computed(() => {
  return (props.computeNodes?.length || 0) > 0 || (customValue.value?.targets?.length || 0) > 0
})

const globalDefaultLabel = computed(() => {
  const targets = props.globalDefault?.targets || []
  if (!targets.length) return t('system.docReaderRouting.noGlobalDefault')
  return targets
    .map(target => `${target.model_name || target.model_id} (${formatNodeHost(target.node_origin)})`)
    .join(' → ')
})

function formatNodeHost(origin: string): string {
  if (origin === 'local') return t('system.docReaderRouting.localExecution')
  return origin.replace(/^https?:\/\//, '')
}

function emitRoute(value: ComputeTextRouteConfig) {
  emit('update:modelValue', value)
}

function onModeChange(value: string | number | boolean) {
  if (value === 'inherit') {
    emitRoute({ mode: 'inherit', targets: [] })
    return
  }
  if (value === 'local') {
    emitRoute({ mode: 'local', targets: [] })
    return
  }
  if (value !== 'custom') return
  const current = props.modelValue
  if (current?.targets?.length) {
    emitRoute({ ...current, mode: 'custom' })
    return
  }
  const inherited = props.globalDefault
  emitRoute({
    mode: 'custom',
    targets: inherited?.targets?.map(target => ({ ...target })) || [],
    fallback_to_local: Boolean(inherited?.fallback_to_local),
  })
}

function onCustomRouteChange(value: ComputeTextRouteConfig | null) {
  if (!value?.targets?.length) {
    emitRoute({ mode: 'inherit', targets: [] })
    return
  }
  emitRoute({ ...value, mode: 'custom' })
}
</script>

<style lang="less" scoped>
.compute-route-binding {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}

.compute-route-header {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.compute-route-label {
  font-weight: 500;
  color: var(--td-text-color-primary);
}

.compute-route-desc {
  margin: 0;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  line-height: 1.5;
}

.compute-route-summary {
  padding: 8px 10px;
  border-radius: 6px;
  background: var(--td-bg-color-container-hover);
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  line-height: 1.5;
}

.compute-route-summary strong {
  color: var(--td-text-color-primary);
  font-weight: 500;
}

.compute-route-custom {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.muted {
  margin: 0;
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
}
</style>
