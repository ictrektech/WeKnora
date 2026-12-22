import { ref, watch, h } from 'vue'
import { defineStore } from 'pinia'
import { get, put } from '@/utils/request'
import { useAuthStore } from './auth'
import { NotifyPlugin } from 'tdesign-vue-next'
import { listArchiveNotifications, listArchiveReminderCandidates } from '@/api/smart-archive'

export const useArchiveAccess = defineStore('archiveAccess', () => {
  const auth = useAuthStore()
  const enabled = ref(false)
  const pending = ref(0)
  const busy = ref(false)
  const shown = new Set<string>()
  let generation = 0
  async function notify() {
    if (!enabled.value || !auth.effectiveTenantId) return
    const ticket = generation
    const result = await listArchiveNotifications(true).catch(() => null)
    if (ticket !== generation || !result?.data?.length) return
    const next = result.data.find((item) => !shown.has(item.id))
    if (!next) return
    shown.add(next.id)
    NotifyPlugin.info({
      title: next.title,
      content: () =>
        h(
          'a',
          {
            href: new URL('platform/smart-archive?notice=' + encodeURIComponent(next.id), document.baseURI)
              .href,
          },
          next.body || next.title,
        ),
    })
  }
  async function refresh(value?: boolean) {
    const ticket = ++generation
    const url = '/api/v1/archive/access'
    busy.value = true
    try {
      type Result = { data: { enabled: boolean } }
      const result = value === undefined ? await get<Result>(url) : await put<Result>(url, { enabled: value })
      if (ticket !== generation) return
      enabled.value = !!result.data.enabled
      if (enabled.value) {
        void notify()
        const response = await listArchiveReminderCandidates().catch(() => null)
        if (ticket === generation) pending.value = response?.data?.length ?? 0
      } else pending.value = 0
    } catch (error) {
      if (ticket === generation && value === undefined) enabled.value = false
      if (value !== undefined) throw error
    } finally {
      if (ticket === generation) busy.value = false
    }
  }
  watch(
    () => auth.effectiveTenantId,
    () => {
      enabled.value = false
      pending.value = 0
      shown.clear()
      void refresh()
    },
  )
  return { enabled, pending, busy, notify, load: () => refresh(), save: (value: boolean) => refresh(value) }
})
