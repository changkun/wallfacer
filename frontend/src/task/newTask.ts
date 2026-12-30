// The task that is being written. It lives apart from the dialog, so that
// closing the dialog loses nothing, and the prompt, its files and its issue outlive the page.
import { defineStore } from 'pinia';
import { computed, reactive, ref, toRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { AttachedFile } from '../api/types';
import type { TaskAbout } from '../api/types.gen';
import { t } from '../i18n';
import { ME, writeTask } from '../team/form';
import { useTeamStore } from '../team/team';
import { useProjectsStore } from '../projects/projects';
import { ROUTINES } from '../lib/links';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useAction } from '../ui/action';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { create, newForm, problemOf, startsNow, type Beginning, type TaskForm } from './taskForm';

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
  const form = reactive({ ...newForm(projects.forNew), prompt: getStored(DRAFT_KEY) ?? '', ...keptFor(useOpenWorkspaceStore().id) });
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

  const problem = computed(() => (who.value === ME ? problemOf(form) : form.prompt.trim() ? '' : t('Describe the task.')));
  /** How it begins in the window that is open: that of a routine repeats before anything is set. */
  const beginsWith = ref<Beginning | null>(null);
  const empty = () => { const form = newForm(projects.forNew); return beginsWith.value ? { ...form, begin: beginsWith.value } : form; };
  const untouched = computed(() => JSON.stringify(form) === JSON.stringify(empty()) && !forOthers.title && !forOthers.needs.length);
  const tasks = useTaskStore();
  /** Whether an agent begins with it as soon as it is added. Of a task for somebody else, that is up to them. */
  const starts = computed(() => who.value === ME && startsNow(form, tasks.find));
  /** What repeats is a routine, and is called so. */
  const routine = computed(() => who.value === ME && form.begin === 'repeat');

  function clear() {
    Object.assign(form, empty());
    forgetOthers();
  }

  const router = useRouter();
  const adding = useAction(async () => {
    const made = routine.value ? 'routine' : 'task';
    if (who.value === ME) await create(form, starts.value);
    else await writeTask(team.board!, forOthers, who.value);
    clear();
    return made;
  }, {
    failed: t('The task was not added.'), inline: true,
    // A task is seen on the board. A routine is in a list of its own.
    done: (made) => (made === 'routine' ? t('Routine added.') : ''), next: () => ({ label: t('Open'), run: () => void router.push(ROUTINES) }),
  });

  /** For a window in which it begins in one way. Answers what takes that back. */
  function beginAs(way: Beginning): () => void {
    const before = form.begin;
    beginsWith.value = form.begin = way;
    return () => {
      beginsWith.value = null;
      if (form.begin === way) form.begin = before;
    };
  }

  /** Answers whether it was added. */
  async function add(): Promise<boolean> {
    return !problem.value && adding.run();
  }

  return { form, who, forOthers, problem, untouched, routine, starts, clear, beginAs, add, busy: computed(() => adding.busy()), error: adding.error };
});
