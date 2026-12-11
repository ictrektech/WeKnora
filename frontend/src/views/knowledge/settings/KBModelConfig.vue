<template>
  <div class="kb-model-config">
    <div class="section-header">
      <h2>{{ $t('knowledgeEditor.models.title') }}</h2>
      <p class="section-description">{{ $t('knowledgeEditor.models.description') }}</p>
    </div>

    <div class="settings-group">
      <!-- LLM 大语言模型 -->
      <div class="setting-row" data-guide="kb-create-llm">
        <div class="setting-info">
          <label>{{ $t('knowledgeEditor.models.llmLabel') }} <span class="required">*</span></label>
          <p class="desc">{{ $t('knowledgeEditor.models.llmDesc') }}</p>
        </div>
        <div class="setting-control">
          <ModelSelector
            ref="llmSelectorRef"
            model-type="KnowledgeQA"
            :selected-model-id="config.llmModelId"
            :all-models="allModels"
            @update:selected-model-id="handleLLMChange"
            @add-model="handleAddModel('chat')"
            :placeholder="$t('knowledgeEditor.models.llmPlaceholder')"
          />
        </div>
      </div>

      <!-- 摘要算力节点模型（仅文档库且存在已发现文本推理节点或已保存配置时显示） -->
      <div
        v-if="!isFaq && ((computeTextNodes && computeTextNodes.length > 0) || (config.summaryComputeConfig?.targets && config.summaryComputeConfig.targets.length > 0) || (computeTextDefaults?.summary?.targets && computeTextDefaults.summary.targets.length > 0))"
        class="setting-row setting-row-vertical"
      >
        <ComputeTextRouteBinding
          :model-value="config.summaryComputeConfig || null"
          :compute-nodes="computeTextNodes"
          :global-default="computeTextDefaults?.summary || null"
          :label="$t('system.docReaderRouting.summaryComputeLabel')"
          :description="$t('system.docReaderRouting.summaryComputeDescription')"
          :placeholder="$t('system.docReaderRouting.computeModelPlaceholder')"
          @update:model-value="handleSummaryComputeChange"
        />
      </div>

      <!-- Embedding 嵌入模型: RAG 检索启用时必填; 纯 Wiki 时可选(用于目录归类相似度) -->
      <div v-if="ragEnabled !== false || wikiEnabled" class="setting-row" data-guide="kb-create-embedding">
        <div class="setting-info">
          <label>
            {{ $t('knowledgeEditor.models.embeddingLabel') }}
            <span v-if="ragEnabled" class="required">*</span>
            <span v-else-if="wikiEnabled" class="optional">{{ $t('knowledgeEditor.models.embeddingOptional') }}</span>
          </label>
          <p class="desc">
            {{ (wikiEnabled && ragEnabled === false)
              ? $t('knowledgeEditor.models.embeddingWikiOptionalDesc')
              : $t('knowledgeEditor.models.embeddingDesc') }}
          </p>
        </div>
        <div class="setting-control setting-control--stacked">
          <ModelSelector
            ref="embeddingSelectorRef"
            model-type="Embedding"
            :selected-model-id="config.embeddingModelId"
            :all-models="allModels"
            :disabled="ragEnabled && hasFiles"
            :clearable="ragEnabled === false && wikiEnabled"
            @update:selected-model-id="handleEmbeddingChange"
            @add-model="handleAddModel('embedding')"
            :placeholder="$t('knowledgeEditor.models.embeddingPlaceholder')"
          />
          <p v-if="ragEnabled && hasFiles" class="locked-hint">
            <t-icon name="lock-on" class="locked-hint-icon" />
            <span>{{ $t('knowledgeEditor.models.embeddingLocked') }}</span>
          </p>
        </div>
      </div>

      <!-- Wiki 合成模型 (仅当 Wiki 启用时显示) -->
      <div v-if="wikiEnabled" class="setting-row">
        <div class="setting-info">
          <label>{{ $t('knowledgeEditor.wiki.synthesisModelLabel') }}</label>
          <p class="desc">{{ $t('knowledgeEditor.wiki.synthesisModelTip') }}</p>
        </div>
        <div class="setting-control">
          <ModelSelector
            model-type="KnowledgeQA"
            :selected-model-id="config.wikiSynthesisModelId"
            :all-models="allModels"
            clearable
            @update:selected-model-id="handleWikiModelChange"
            @add-model="handleAddModel('knowledgeqa')"
            :placeholder="$t('knowledgeEditor.wiki.synthesisModelPlaceholder')"
          />
        </div>
      </div>

    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useUIStore } from '@/stores/ui'
import ModelSelector from '@/components/ModelSelector.vue'
import ComputeTextRouteBinding from '@/components/ComputeTextRouteBinding.vue'
import type {
  ComputeTextDefaults,
  ComputeTextNodeModels,
  ComputeTextRouteConfig,
} from '@/api/system/computeText'
import { useI18n } from 'vue-i18n'

interface ModelConfig {
  llmModelId?: string
  embeddingModelId?: string
  vllmModelId?: string
  wikiSynthesisModelId?: string
  summaryComputeConfig?: ComputeTextRouteConfig | null
}

interface Props {
  config: ModelConfig
  hasFiles: boolean
  isFaq?: boolean
  wikiEnabled?: boolean
  ragEnabled?: boolean
  allModels?: any[]
  computeTextNodes?: ComputeTextNodeModels[]
  computeTextDefaults?: ComputeTextDefaults | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:config': [value: ModelConfig]
}>()

const uiStore = useUIStore()
const { t } = useI18n()

const llmSelectorRef = ref<InstanceType<typeof ModelSelector>>()
const embeddingSelectorRef = ref<InstanceType<typeof ModelSelector>>()

const handleLLMChange = (modelId: string) => {
  emit('update:config', {
    ...props.config,
    llmModelId: modelId
  })
}

const handleSummaryComputeChange = (route: ComputeTextRouteConfig | null) => {
  emit('update:config', {
    ...props.config,
    summaryComputeConfig: route
  })
}

const handleEmbeddingChange = (modelId: string) => {
  emit('update:config', {
    ...props.config,
    embeddingModelId: modelId
  })
}

const handleWikiModelChange = (modelId: string) => {
  emit('update:config', {
    ...props.config,
    wikiSynthesisModelId: modelId
  })
}

const handleAddModel = (subSection: string) => {
  uiStore.openSettings('models', subSection)
}
</script>

<style lang="less" scoped>
.kb-model-config {
  width: 100%;
}

.section-header {
  margin-bottom: 20px;

  h2 {
    font-size: var(--app-text-3xl);
    font-weight: 600;
    color: var(--td-text-color-primary);
    margin: 0 0 6px 0;
  }

  .section-description {
    font-size: var(--app-text-base);
    color: var(--td-text-color-secondary);
    margin: 0;
    line-height: 1.5;
  }
}

.settings-group {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.setting-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 16px 0;
  border-bottom: 1px solid var(--td-component-stroke);

  &:last-child {
    border-bottom: none;
  }
}

.setting-row-vertical {
  flex-direction: column;
  gap: 8px;
}

.setting-info {
  flex: 0 0 40%;
  max-width: 40%;
  padding-right: 24px;

  label {
    font-size: var(--app-text-lg);
    font-weight: 500;
    color: var(--td-text-color-primary);
    display: block;
    margin-bottom: 4px;

    .required {
      color: var(--td-error-color);
      margin-left: 2px;
    }

    .optional {
      color: var(--td-text-color-placeholder);
      font-size: var(--app-text-sm);
      font-weight: 400;
      margin-left: 4px;
    }
  }

  .desc {
    font-size: var(--app-text-md);
    color: var(--td-text-color-secondary);
    margin: 0;
    line-height: 1.5;
  }
}

.setting-control {
  flex: 0 0 55%;
  max-width: 55%;
  display: flex;
  justify-content: flex-end;
  align-items: flex-start;

  &--stacked {
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
  }
}

.locked-hint {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  font-size: var(--app-text-sm);
  line-height: 18px;
  color: var(--td-text-color-secondary);

  .locked-hint-icon {
    flex-shrink: 0;
    margin-top: 2px;
    font-size: var(--app-text-base);
    color: var(--td-text-color-placeholder);
  }
}
</style>

