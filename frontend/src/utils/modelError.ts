export interface FormattedModelError {
  message: string
  action?: string
  rawError?: string
  code?: string
  modelName?: string
  isFriendly: boolean
}

export function extractNativeModelName(name?: string): string {
  const trimmed = (name || '').trim()
  if (!trimmed) return ''
  if (trimmed.startsWith('v-scheduler/')) {
    const parts = trimmed.split('/')
    if (parts.length >= 3) {
      return parts.slice(2).join('/')
    }
  }
  if (trimmed.startsWith('model-hub/')) {
    return trimmed.slice('model-hub/'.length)
  }
  return trimmed
}

function roleLabel(modelType: string | undefined, modelName: string, isZh: boolean): string {
  switch (modelType) {
    case 'Embedding':
    case 'embedding':
      return isZh ? '向量模型' : 'Embedding model'
    case 'Rerank':
    case 'rerank':
      return isZh ? '重排模型' : 'Rerank model'
    case 'KnowledgeQA':
    case 'chat':
      return isZh ? '对话模型' : 'Chat model'
    case 'VLLM':
    case 'vllm':
      return isZh ? '视觉模型' : 'Vision model'
    case 'ASR':
    case 'asr':
      return isZh ? '语音模型' : 'ASR model'
  }
  const lower = modelName.toLowerCase()
  if (lower.includes('ollama-embedding') || lower.includes('bge-m3') || lower.includes('embed')) {
    return isZh ? '向量模型' : 'Embedding model'
  }
  if (lower.includes('ollama-rerank') || lower.includes('rerank')) {
    return isZh ? '重排模型' : 'Rerank model'
  }
  if (lower.includes('ollama-qa')) {
    return isZh ? '对话模型' : 'Chat model'
  }
  return isZh ? '模型' : 'Model'
}

export interface ModelErrorInput {
  error?: string
  error_en?: string
  message?: string
  message_en?: string
  error_action?: string
  error_action_en?: string
  error_code?: string
  model_name?: string
  raw_error?: string
}

/**
 * Translates V-Scheduler / unavailable-model errors into actionable zh-CN / en-US
 * messages while keeping the original diagnostic string for collapsible details.
 */
export function formatModelError(
  input: string | ModelErrorInput | null | undefined,
  locale: string,
  fallbackModelName?: string,
  modelType?: string,
): FormattedModelError {
  const isZh = !locale || locale.toLowerCase().startsWith('zh')
  const obj: ModelErrorInput = typeof input === 'string' ? { error: input } : (input || {})
  const rawCandidate = (obj.raw_error || obj.error || obj.message || '').trim()
  const native = extractNativeModelName(obj.model_name || fallbackModelName)

  // If the backend already provided a structured translated error, localize it directly.
  if (obj.error_code) {
    const primary = isZh
      ? (obj.error || obj.message || rawCandidate)
      : (obj.error_en || obj.message_en || obj.error || obj.message || rawCandidate)
    const action = isZh ? obj.error_action : (obj.error_action_en || obj.error_action)
    return {
      message: primary,
      action,
      rawError: obj.raw_error || rawCandidate,
      code: obj.error_code,
      modelName: native || undefined,
      isFriendly: true,
    }
  }

  const lower = rawCandidate.toLowerCase()
  const role = roleLabel(modelType, obj.model_name || fallbackModelName || rawCandidate, isZh)
  const subject = native ? `${role} ${native}` : role

  if (lower.includes('scheduler gateway binding required')) {
    return {
      code: 'SCHEDULER_BINDING_REQUIRED',
      modelName: native || undefined,
      message: isZh
        ? `${subject} 尚未完成 V-Scheduler 网关绑定，请等待自动绑定完成或在 V-Scheduler 中检查应用绑定状态后重试。`
        : `${subject} is not bound to the V-Scheduler gateway yet. Wait for automatic binding or check app binding status in V-Scheduler and retry.`,
      action: isZh
        ? '打开 V-Scheduler 检查 HybRAG 绑定状态，完成后返回重新检查。'
        : 'Open V-Scheduler to verify HybRAG binding status, then return and recheck.',
      rawError: rawCandidate,
      isFriendly: true,
    }
  }

  if (lower.includes('model_catalog_initializing') || lower.includes('model catalog is initializing')) {
    return {
      code: 'SCHEDULER_CATALOG_INITIALIZING',
      modelName: native || undefined,
      message: isZh
        ? `${subject} 正在初始化模型目录，请稍候片刻后重试。`
        : `${subject} catalog is initializing in V-Scheduler. Please wait a moment and retry.`,
      action: isZh
        ? '等待 V-Scheduler 完成启动与模型发现后重试。'
        : 'Wait for V-Scheduler startup and model discovery to finish, then retry.',
      rawError: rawCandidate,
      isFriendly: true,
    }
  }

  if (
    lower.includes('upstream_unavailable')
    || lower.includes('upstream is not ready')
    || lower.includes('built-in inference backend is unavailable')
  ) {
    return {
      code: 'SCHEDULER_UPSTREAM_UNAVAILABLE',
      modelName: native || undefined,
      message: isZh
        ? `${subject} 对应的推理服务暂不可用，请在 V-Scheduler 中检查服务健康状态后重试。`
        : `The inference backend for ${subject} is temporarily unavailable. Check its health in V-Scheduler and retry.`,
      action: isZh
        ? '在 V-Scheduler 中检查推理后端健康状态，恢复后重试。'
        : 'Check inference backend health in V-Scheduler and retry once healthy.',
      rawError: rawCandidate,
      isFriendly: true,
    }
  }

  if (
    lower.includes('unknown model or upstream')
    || (lower.includes('not_found') && (lower.includes('v-scheduler') || lower.includes('model') || (fallbackModelName || '').startsWith('v-scheduler/')))
    || lower.includes('not ready in v-scheduler')
  ) {
    return {
      code: 'SCHEDULER_MODEL_NOT_INSTALLED',
      modelName: native || undefined,
      message: isZh
        ? `${subject} 尚未安装或未就绪，请在 V-Scheduler 中下载该模型后重试。`
        : `${subject} is not installed or ready yet. Download it in V-Scheduler and retry.`,
      action: isZh
        ? '前往 V-Scheduler 下载或启用该模型，完成后返回模型管理页点击「重新检查」。'
        : 'Download or enable this model in V-Scheduler, then click Recheck in Model Settings.',
      rawError: rawCandidate,
      isFriendly: true,
    }
  }

  return {
    message: rawCandidate,
    rawError: undefined,
    isFriendly: false,
  }
}
