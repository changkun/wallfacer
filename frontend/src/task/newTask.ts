// The task that is being written. It lives apart from the dialog, so that
// closing the dialog loses nothing, and the prompt, its files and its issue outlive the page.
import { defineStore } from 'pinia';
import { computed, reactive, ref, toRef, watch } from 'vue';
import { api } from '../api/client';
import type { AttachedFile } from '../api/types';
import type { TaskAbout } from '../api/types.gen';
import { ME, writeTask } from '../team/form';
import { useTeamStore } from '../team/team';
import { useProjectsStore } from '../projects/projects';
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
  const projects = useProjectsStore();
  const form = reactive({ ...emptyForm(projects.forNew), prompt: getStored(DRAFT_KEY) ?? '', ...keptFor(useOpenWorkspaceStore().id) });
  watch(() => form.prompt, (text) => {
    if (text.trim()) setStored(DRAFT_KEY, text);
    else removeStored(DRAFT_KEY);
  }, { flush: 'sync' });

  // On a board that a team shares, somebody else can be the one who does it. They have no use
  // for the rest of the form.
  const team = useTeamStore();
  const workspace = useOpenWorkspaceStore();
  const askedWho = ref(ME);
  const who = computed({ get: () => (team.board ? askedWho.value : ME), set: (person) => { askedWho.value = person; } });
  const forOthers = reactive({
    title: '', text: toRef(form, 'prompt'), criteria: toRef(form, 'criteria'), project: toRef(form, 'project'), tags: toRef(form, 'tags'), needs: [] as string[],
    files: toRef(form, 'files'),
  });
  const forgetOthers = () => { askedWho.value = ME; Object.assign(forOthers, { title: '', needs: [] }); };
  watch(() => workspace.id, forgetOthers);

  // Another workspace has other tasks to wait for, other files and other issues.
  watch(() => workspace.id, (id) => { Object.assign(form, { project: projects.forNew, dependsOn: [], ...keptFor(id) }); });
  watch(() => projects.forNew, (project) => { form.project = project; });
  watch(() => form.files, (files) => store(FILES_KEY + workspace.id, files, !files.length), { flush: 'sync' });
  watch(() => form.about, (about) => store(ABOUT_KEY + workspace.id, about, !about), { flush: 'sync' });

  const problem = computed(() => (who.value === ME ? problemOf(form) : form.prompt.trim() ? '' : 'Write what is to be done.'));
  const untouched = computed(() => JSON.stringify(form) === JSON.stringify(emptyForm(projects.forNew)) && !forOthers.title && !forOthers.needs.length);
  const label = computed(() => {
    if (who.value !== ME) return 'Add the task';
    if (form.begin === 'repeat') return 'Add the routine';
    const n = form.split ? paragraphs(form.prompt).length : 1;
    return n > 1 ? `Add ${n} tasks` : 'Add the task';
  });

  function clear() {
    Object.assign(form, emptyForm(projects.forNew));
    forgetOthers();
  }

  const adding = useAction(async () => {
    if (who.value === ME) {
      const { path, body } = creationOf(form);
      await api('POST', inWorkspace(path), body);
    } else {
      await writeTask(team.board!, forOthers, who.value);
    }
    clear();
  }, { failed: 'Nothing was added.', inline: true });

  /** Answers whether it was added. */
  async function add(): Promise<boolean> {
    return !problem.value && adding.run();
  }

  return { form, who, forOthers, problem, untouched, label, clear, add, busy: computed(() => adding.busy()), error: adding.error };
});
