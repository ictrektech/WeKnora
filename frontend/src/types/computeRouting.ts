export const computeRoutingLabels = {
  order: 'system.docReaderRouting.order',
  rotate: 'system.docReaderRouting.rotate',
  weight: 'system.docReaderRouting.weighted',
} as const

export type ComputeRoutingStrategy = keyof typeof computeRoutingLabels
