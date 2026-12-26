// The task that is being written. It lives apart from the dialog, so that
// closing the dialog loses nothing, and the prompt and its files outlive the page.
import { defineStore } from 'pinia';
import { computed, reactive, watch } from 'vue';
import { api } from '../api/client';
import type { AttachedFile } from '../api/types';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useAction } from '../ui/action';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { creationOf, emptyForm, paragraphs, problemOf } from './taskForm';

const DRAFT_KEY = 'wallfacer-new-task-draft';
const FILES_KEY = 'wallfacer-new-task-files:'; // and the workspace, which has the files

function filesOf(workspace: string): AttachedFile[] {
  try {
    const kept: unknown = JSON.parse(getStored(FILES_KEY + workspace) ?? '[]');
    return Array.isArray(kept) ? kept as AttachedFile[] : [];
  } catch {
    return [];
  }
}

export const useNewTaskStore = defineStore('newTask', () => {
  const form = reactive({ ...emptyForm(), prompt: getStored(DRAFT_KEY) ?? '', files: filesOf(useOpenWorkspaceStore().id) });
  watch(() => form.prompt, (text) => {
    if (text.trim()) setStored(DRAFT_KEY, text);
    else removeStored(DRAFT_KEY);
  }, { flush: 'sync' });

  // Another workspace has other tasks to wait for, and other files.
  const workspace = useOpenWorkspaceStore();
  watch(() => workspace.id, (id) => { Object.assign(form, { dependsOn: [], files: filesOf(id) }); });
  watch(() => form.files, (files) => {
    if (files.length) setStored(FILES_KEY + workspace.id, JSON.stringify(files));
    else removeStored(FILES_KEY + workspace.id);
  }, { flush: 'sync' });

  const problem = computed(() => problemOf(form));
  const untouched = computed(() => JSON.stringify(form) === JSON.stringify(emptyForm()));
  const label = computed(() => {
    if (form.begin === 'repeat') return 'Add the routine';
    const n = form.split ? paragraphs(form.prompt).length : 1;
    return n > 1 ? `Add ${n} tasks` : 'Add the task';
  });

  function clear() { Object.assign(form, emptyForm()); }

  const adding = useAction(async () => {
    const { path, body } = creationOf(form);
    await api('POST', inWorkspace(path), body);
    clear();
  }, { failed: 'Nothing was added.', inline: true });

  /** Answers whether it was added. */
  async function add(): Promise<boolean> {
    return !problem.value && adding.run();
  }

  return { form, problem, untouched, label, clear, add, busy: computed(() => adding.busy()), error: adding.error };
});
