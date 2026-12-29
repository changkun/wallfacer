// The files that a task changed last, as the server knows them from git: whose work a file is
// that somebody opens, and what there is to look at.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import type { TouchedFile } from '../api/types';
import { basename, folderNames, parentOf, pathIn } from '../lib/paths';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** What one task changed, the newest file first. */
export interface Work { task: TouchedFile['task']; at: string; files: TouchedFile[] }

export const pathOf = (file: TouchedFile) => pathIn(file.folder, file.path);

export const useTouchedStore = defineStore('touchedFiles', () => {
  const workspace = useOpenWorkspaceStore();
  const list = useResource<TouchedFile[]>(
    async (signal) => (workspace.id ? call('GET /files/touched', { signal }) : []),
    { forgetOn: [() => workspace.id, () => workspace.foldersKey] },
  );

  const works = computed(() => {
    const byTask = new Map<string, Work>();
    for (const file of list.data.value ?? []) {
      const work = byTask.get(file.task.id);
      if (work) work.files.push(file);
      else byTask.set(file.task.id, { task: file.task, at: file.at, files: [file] });
    }
    return [...byTask.values()];
  });
  /** The task that changed the file last, when it is known. */
  const taskOf = (path: string) => list.data.value?.find((file) => pathOf(file) === path)?.task;

  const names = computed(() => folderNames(workspace.folders));
  /** Where a file is, beside its name: its folders, after that of the workspace where there are several. */
  function placeOf(file: TouchedFile): string {
    const folder = workspace.folders.length > 1 ? names.value.get(file.folder) ?? basename(file.folder) : '';
    return [folder, parentOf(file.path)].filter(Boolean).join('/');
  }

  // Its parts are refs, which the store would take out.
  return { list: markRaw(list), works, taskOf, placeOf };
});
