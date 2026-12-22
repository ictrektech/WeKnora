import { get, patch, post, put, postUpload } from '@/utils/request'
import type { ArchiveDocument, ArchiveApiResponse } from '@/api/smart-archive'

export type Folder = { id: string; parent_id: string; name: string; members: string }
export type Field = {
  name: string
  kind: string
  required: boolean
  hint: string
  pattern: string
  days?: number
}
export type Definition = { fields: Field[]; states: string[] }
export type Template = { id: string; version: number; name: string; definition: string }
export type Space = { folders: Folder[] | null; editable: string[]; templates: Template[] | null }
export type History = { changes: { actor: string; detail: string; created_at: string }[]; text: string }
export type Metadata = {
  tags?: string
  template_id?: string
  status?: string
  close?: boolean
  review?: boolean
  link?: string
  reject?: boolean
}
const root = '/api/v1/archive'
export const workspace = () => get<ArchiveApiResponse<Space>>(root + '/workspace')
export const history = (id: string) =>
  get<ArchiveApiResponse<History>>(root + '/documents/' + id + '/history')
export const trash = () => get<ArchiveApiResponse<ArchiveDocument[]>>(root + '/documents?trash=true')
export const metadata = (id: string, value: Metadata) => patch(root + '/documents/' + id + '/metadata', value)
export const folder = (name: string, parent_id: string, members = '{}', id = '') =>
  id
    ? put<ArchiveApiResponse<Folder>>(root + '/folders/' + id, { name, parent_id, members })
    : post<ArchiveApiResponse<Folder>>(root + '/folders', { name, parent_id, members })
export const template = (name: string, definition: Definition) =>
  post(root + '/templates', { name, definition: JSON.stringify(definition) })
export const assistant = (question: string, ids: string[], mode = 'ask') =>
  post<ArchiveApiResponse<{ answer: string; ids: string[] }>>(root + '/assistant', { mode, question, ids })

export function folderPath(f: Folder, all: Folder[]) {
  const names = [f.name]
  let id = f.parent_id
  while (id && names.length <= all.length) {
    const parent = all.find((x) => x.id === id)
    if (!parent) break
    names.unshift(parent.name)
    id = parent.parent_id
  }
  return names.join(' / ')
}

export async function sample(file: File) {
  if (/\.(txt|csv|md)$/i.test(file.name)) return file.slice(0, 20000).text()
  const data = new FormData()
  data.append('file', file)
  const response = (await postUpload(root + '/samples', data)) as ArchiveApiResponse<{ text: string }>
  return response.data.text
}
