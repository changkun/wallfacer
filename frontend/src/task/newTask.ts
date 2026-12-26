// The task that is being written. It lives apart from the dialog, so that
// closing the dialog loses nothing, and the prompt, its files and its issue outlive the page.
import { defineStore } from 'pinia';
import { computed, reactive, watch } from 'vue';
import { api } from '../api/client';
import type { AttachedFile } from '../api/types';
import type { TaskAbout } from '../api/types.gen';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useAction } from '../ui/action';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { creationOf, emptyForm, paragraphs, problemOf, type TaskForm } from './taskForm';

const DRAFT_KEY = 'wallfacer-new-task-draft';
// Each with the workspace after it, which has the files and the repository of the issue.
const FILES_KEY = 'wallfacer-new-task-files:';
const ABOUT_KEY = 'wallfacer-new-task-about:';

function stored(key: string): unknown {
  try {
    return JSON.parse(getStored(key) ?? 'null');
  } catch {
    return null;
  }
}
function store(key: string, value: unknown, nothing: boolean) {
  if (nothing) removeStored(key);
  else setStored(key, JSON.stringify(value));
}
function keptFor(workspace: string): Pick<TaskForm, 'files' | 'about'> {
  const files = stored(FILES_KEY + workspace);
  return { files: Array.isArray(files) ? files as AttachedFile[] : [], about: stored(ABOUT_KEY + workspace) as TaskAbout | null };
}

export const useNewTaskStore = defineStore('newTask', () => {
  const form = reactive({ ...emptyForm(), prompt: getStored(DRAFT_KEY) ?? '', ...keptFor(useOpenWorkspaceStore().id) });
  watch(() => form.prompt, (text) => {
    if (text.trim()) setStored(DRAFT_KEY, text);
    else removeStored(DRAFT_KEY);
  }, { flush: 'sync' });

  // Another workspace has other tasks to wait for, other files and other issues.
  const workspace = useOpenWorkspaceStore();
  watch(() => workspace.id, (id) => { Object.assign(form, { dependsOn: [], ...keptFor(id) }); });
  watch(() => form.files, (files) => store(FILES_KEY + workspace.id, files, !files.length), { flush: 'sync' });
  watch(() => form.about, (about) => store(ABOUT_KEY + workspace.id, about, !about), { flush: 'sync' });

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
