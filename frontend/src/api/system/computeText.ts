import { get } from '@/utils/request'

export interface ComputeTextModelInfo {
  id: string
  name: string
  display_name?: string
  context_window?: number
}

export interface ComputeTextNodeModels {
  origin: string
  models: ComputeTextModelInfo[]
}

export type ComputeTextRouteMode = 'inherit' | 'local' | 'custom'

export interface ComputeTextTarget {
  node_origin: string
  model_id: string
  model_name?: string
}

export interface ComputeTextRouteConfig {
  mode?: ComputeTextRouteMode
  targets?: ComputeTextTarget[]
  fallback_to_local?: boolean
}

export interface ComputeTextDefaults {
  summary?: ComputeTextRouteConfig | null
  question?: ComputeTextRouteConfig | null
}

export interface ComputeTextModelsResponse {
  available: boolean
  nodes: ComputeTextNodeModels[]
  defaults?: ComputeTextDefaults | null
}

export async function listComputeTextModels(): Promise<ComputeTextModelsResponse> {
  try {
    const res = await get<ComputeTextModelsResponse>('/api/v1/system/compute-text-models')
    return {
      available: Boolean(res?.available),
      nodes: Array.isArray(res?.nodes) ? res.nodes : [],
      defaults: res?.defaults || null,
    }
  } catch {
    return { available: false, nodes: [], defaults: null }
  }
}
