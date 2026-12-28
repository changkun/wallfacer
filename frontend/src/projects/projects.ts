// The projects of the open workspace, and the one whose work the pages show. A workspace has
// always one, which has no ID, and while there is no other, no screen speaks of projects.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { Project, SpecNode } from '../api/types';
import { getStored, removeStored, setStored } from '../lib/storage';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';

export const FIRST = '';
export const ALL = '*';

// Each with the workspace after it.
const VIEW_KEY = 'wallfacer-project:';
const KNOWN_KEY = 'wallfacer-projects:';

/** The part of a request that says where new work belongs. */
export const inProject = (id: string) => (id ? { project: id } : {});

/** What somebody can choose. One that is closed is there only while it is the one chosen. */
export const choicesOf = (projects: readonly Pick<Project, 'id' | 'name' | 'closed'>[], chosen: string) =>
  projects.filter((p) => !p.closed || p.id === chosen).map((p) => ({ value: p.id, label: p.name }));

/** What can be moved to another project. A spec goes with those below it. */
export interface Work { tasks?: string[]; chats?: string[]; notes?: string[]; specs?: { folder: string; path: string }[] }

export const specsOf = ({ workspace, path }: Pick<SpecNode, 'path'> & { workspace: string }): Work => ({ specs: [{ folder: workspace, path }] });

function known(workspace: string): Project[] {
  try {
    const all: unknown = JSON.parse(getStored(KNOWN_KEY + workspace) ?? '[]');
    return Array.isArray(all) ? all as Project[] : [];
  } catch {
    return [];
  }
}

const at = (id: string) => inWorkspace(`/projects/${encodeURIComponent(id || 'first')}`);

export const useProjectsStore = defineStore('projects', () => {
  const workspace = useOpenWorkspaceStore();

  // From the last visit until the server has told them, so that nothing moves when it does.
  const all = ref(known(workspace.id));
  const asked = ref(getStored(VIEW_KEY + workspace.id) ?? ALL);
  watch(() => workspace.id, (id) => {
    all.value = known(id);
    asked.value = getStored(VIEW_KEY + id) ?? ALL;
  }, { flush: 'sync' });

  /** What the server says that there is now. */
  function tell(projects: Project[]) {
    all.value = projects;
    if (projects.length > 1) setStored(KNOWN_KEY + workspace.id, JSON.stringify(projects));
    else removeStored(KNOWN_KEY + workspace.id);
  }

  const several = computed(() => all.value.length > 1);
  const open = computed(() => all.value.filter((p) => !p.closed));
  const closed = computed(() => all.value.filter((p) => p.closed));
  const find = (id: string | undefined) => all.value.find((p) => p.id === (id ?? FIRST));

  /** The project whose work is shown, or ALL. */
  const view = computed(() => (several.value && find(asked.value) ? asked.value : ALL));
  /** Grows when the person chooses what is shown. */
  const choices = ref(0);
  function show(id: string) {
    asked.value = id;
    if (id === ALL) removeStored(VIEW_KEY + workspace.id);
    else setStored(VIEW_KEY + workspace.id, id);
    choices.value++;
  }
  const shown = computed(() => (view.value === ALL ? undefined : find(view.value)));
  /** Whether work of a project is shown. That of a closed one is only where it was asked for. */
  const shows = (of: string | undefined) => (view.value === ALL ? !find(of)?.closed : view.value === (of ?? FIRST));
  /** What new work belongs to. */
  const forNew = computed(() => (shown.value && !shown.value.closed ? shown.value.id : FIRST));

  /** The name of a project, or '' while there is only one. */
  const nameOf = (id: string | undefined) => (several.value ? find(id)?.name ?? '' : '');
  /** The same beside work on a page: only of what is in a project of its own, and only while the page shows all. */
  const nameBeside = (of: string | undefined) => (of && view.value === ALL ? nameOf(of) : '');

  /** The project whose name and goal are written; without an ID, a new one. */
  const editing = ref<{ id?: string } | null>(null);

  function put(project: Project) {
    const i = all.value.findIndex((p) => p.id === project.id);
    tell(i < 0 ? [...all.value, project] : all.value.with(i, project));
  }
  async function create(project: { name: string; goal: string }) {
    const made = await api<Project>('POST', inWorkspace('/projects'), project);
    put(made);
    show(made.id);
  }
  async function change(id: string, to: { name?: string; goal?: string; closed?: boolean }) {
    put(await api<Project>('PATCH', at(id), to));
    if (to.closed && view.value === id) show(ALL);
  }
  /** Has another member of the team lead a project. */
  const handOn = (id: string, person: string) => api('POST', `${at(id)}/lead`, { person });
  const take = (id: string, work: Work) => api('POST', `${at(id)}/work`, work);

  return { all, open, closed, several, find, view, choices, show, shown, shows, forNew, nameOf, nameBeside, editing, tell, create, change, handOn, take };
});
