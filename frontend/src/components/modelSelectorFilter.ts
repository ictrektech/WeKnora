import type { ModelConfig } from '@/api/model'
import { modelSupportsType } from '../utils/modelDefaults'

export type ModelSelectorType = ModelConfig['type']

export function filterModelsByType(
  allModels: ModelConfig[],
  modelType: ModelSelectorType,
  selectedModelId?: string,
): ModelConfig[] {
  return allModels.filter(
    (m) => modelSupportsType(m, modelType)
      && (!m.status || m.status === 'active' || (Boolean(selectedModelId) && m.id === selectedModelId)),
  )
}
