import * as generated from '../../wailsjs/go/main/App'
import type { model } from '../../wailsjs/go/models'

export type Project = model.Project
export type Task = model.Task
export type Subtask = model.Subtask
// Wails generates model fields as string. Keep the three known values documented
// here while accepting the generated type directly.
export type Status = 'todo' | 'doing' | 'done' | (string & {})
export type TaskPatch = Partial<Pick<model.TaskPatch, 'title' | 'description' | 'group' | 'projectId' | 'dueAt' | 'remindAt' | 'priority' | 'recurrence'>>
export type Backup = model.Backup
export type DataInfo = model.DataInfo
export type Preview = model.Preview
export type FilePreview = model.FilePreview
export type ItemPreview = model.ItemPreview
export type FileOptions = model.FileOptions
export type ItemPick = model.ItemPick
export type ImportFile = model.ImportFile
export type ImportResult = model.ImportResult
export type StatusChange = model.StatusChange
export type Settings = model.Settings
export type FocusSession = model.FocusSession
export type FocusStats = model.FocusStats

export const api = generated

export function errorText(error: unknown): string {
  if (typeof error === 'string') return error
  if (error && typeof error === 'object') {
    const value = error as { message?: unknown; Message?: unknown }
    if (typeof value.message === 'string' && value.message) return value.message
    if (typeof value.Message === 'string' && value.Message) return value.Message
  }
  return '操作没有成功，请稍后重试'
}

export function defaultFileOptions(): FileOptions {
  return {
    mode: 'group',
    targetProjectId: 0,
    newProjectName: '',
    newProjectNameSet: false,
    targetProjectName: '',
  } as FileOptions
}
