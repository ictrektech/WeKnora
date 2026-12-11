export function hasKnowledgeSummaryWarning(item: {
  parse_status?: string
  summary_status?: string
  display_status?: string
}): boolean {
  return item.parse_status === 'completed' &&
    (item.display_status === 'partial' ||
      (item.display_status === undefined && item.summary_status === 'failed'))
}
