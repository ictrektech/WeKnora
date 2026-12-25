import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { Folder } from '@/views/archive/client'

export type ArchiveNavItem = {
  id: string
  icon: string
  label: string
  badge?: number
}

export type ArchiveFolderItem = {
  id: string
  path: string
  raw: Folder
}

type ArchiveNavHandlers = {
  navigate: (id: string, folder?: string) => void
  createFolder: () => void
  configureFolder: (folder: Folder) => void
}

export type ArchiveNavLabels = {
  folders: string
  newFolder: string
  defaultFolder: string
  memberAccess: string
}

export const useArchiveNav = defineStore('archiveNav', () => {
  const tab = ref('home')
  const dir = ref('*')
  const items = ref<ArchiveNavItem[]>([])
  const folders = ref<ArchiveFolderItem[]>([])
  const canCreateFolder = ref(false)
  const canConfigureFolder = ref(false)
  const labels = ref<ArchiveNavLabels>({
    folders: 'Folders',
    newFolder: 'New folder',
    defaultFolder: 'Default folder',
    memberAccess: 'Member access',
  })
  let handlers: ArchiveNavHandlers | null = null

  function bind(next: ArchiveNavHandlers) {
    handlers = next
  }

  function unbind(target: ArchiveNavHandlers) {
    if (handlers === target) handlers = null
  }

  function sync(state: {
    tab: string
    dir: string
    items: ArchiveNavItem[]
    folders: ArchiveFolderItem[]
    canCreateFolder: boolean
    canConfigureFolder: boolean
    labels: ArchiveNavLabels
  }) {
    tab.value = state.tab
    dir.value = state.dir
    items.value = state.items
    folders.value = state.folders
    canCreateFolder.value = state.canCreateFolder
    canConfigureFolder.value = state.canConfigureFolder
    labels.value = state.labels
  }

  function reset() {
    tab.value = 'home'
    dir.value = '*'
    items.value = []
    folders.value = []
    canCreateFolder.value = false
    canConfigureFolder.value = false
  }

  function navigate(id: string, folder = '*') {
    handlers?.navigate(id, folder)
  }

  function createFolder() {
    handlers?.createFolder()
  }

  function configureFolder(folder: Folder) {
    handlers?.configureFolder(folder)
  }

  return {
    tab,
    dir,
    items,
    folders,
    canCreateFolder,
    canConfigureFolder,
    labels,
    bind,
    unbind,
    sync,
    reset,
    navigate,
    createFolder,
    configureFolder,
  }
})
