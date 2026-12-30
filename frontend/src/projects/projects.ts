// The projects of the open workspace, and the one whose work the pages show. A workspace has
// always one, which has no ID, and while there is no other, no work says that it is in it.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import type { Project, SpecNode } from '../api/types';
import { t } from '../i18n';
import { HUES, hueOf } from '../lib/hue';
import { projectNamed } from '../lib/links';
import { getStored, removeStored, setStored } from '../lib/storage';
import { call, type BodyOf } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import type { Head } from '../ui/groups';

export const FIRST = '';
export const ALL = '*';

// Each with the workspace after it.
const VIEW_KEY = 'wallfacer-project:';
const KNOWN_KEY = 'wallfacer-projects:';
const LAST_KEY = 'wallfacer-last-project:';

const SLATE = 'var(--hue-3)';
const COLORS = HUES.filter((h) => h !== SLATE);
/** The color of its mark. That of the first one is no other's. */
export const hueOfProject = (id: string) => (id === FIRST ? SLATE : hueOf(id, COLORS));

/** The part of a request that says where new work belongs. */
export const inProject = (id: string) => (id ? { project: id } : {});

/** What somebody can choose. One that is closed is there only while it is the one chosen. */
export const choicesOf = (projects: readonly Pick<Project, 'id' | 'name' | 'closed'>[], chosen: string) =>
  projects.filter((p) => !p.closed || p.id === chosen).map((p) => ({ value: p.id, label: p.name }));

/** What can be moved to another project. A spec goes with those below it. */
export type Work = BodyOf<'POST /projects/{project}/work'>;

export const specsOf = ({ workspace, path }: Pick<SpecNode, 'path'> & { workspace: string }): Work => ({ specs: [{ folder: workspace, path }] });

/** The name that the server gives the first project until a person has named it. */
export const UNNAMED = 'General';
export const named = <P extends Pick<Project, 'id' | 'name'>>(p: P): P => (p.id === FIRST && p.name === UNNAMED ? { ...p, name: t('General', { as: 'project' }) } : p);

function known(workspace: string): Project[] {
  try {
    const all: unknown = JSON.parse(getStored(KNOWN_KEY + workspace) ?? '[]');
    return Array.isArray(all) ? (all as Project[]).map(named) : [];
  } catch {
    return [];
  }
}

export const useProjectsStore = defineStore('projects', () => {
  const workspace = useOpenWorkspaceStore();

  // From the last visit until the server has told them, so that nothing moves when it does.
  const all = ref(known(workspace.id));
  /** Whether the server has told them. */
  const loaded = ref(false);
  const asked = ref(getStored(VIEW_KEY + workspace.id) ?? ALL);
  watch(() => workspace.id, (id) => {
    all.value = known(id);
    loaded.value = false;
    asked.value = getStored(VIEW_KEY + id) ?? ALL;
  }, { flush: 'sync' });

  /** What the server says that there is now. */
  function tell(projects: Project[]) {
    all.value = projects.map(named);
    loaded.value = true;
    setStored(KNOWN_KEY + workspace.id, JSON.stringify(projects));
  }

  const several = computed(() => all.value.length > 1);
  const open = computed(() => all.value.filter((p) => !p.closed));
  const closed = computed(() => all.value.filter((p) => p.closed));
  const find = (id: string | undefined) => all.value.find((p) => p.id === (id ?? FIRST));

  /** The project whose own page is on the screen. It is shown there, whatever the other pages show. */
  const here = ref<string | null>(null);
  /** The project whose work is shown, or ALL. */
  const view = computed(() => {
    const id = here.value ?? asked.value;
    return several.value && find(id) ? id : ALL;
  });
  /** Whether the work of several is shown together, so that it can be put into groups by them. */
  const together = computed(() => several.value && view.value === ALL);
  /** What stands over the work of one. */
  const headOf = (id: string): Head => { const name = find(id)?.name ?? t('Project'); return { id, name, tile: name, hue: hueOfProject(id) }; };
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

  /** The project whose page was open last, or the first one. */
  function last(): string {
    const id = getStored(LAST_KEY + workspace.id) ?? FIRST;
    return find(id) ? id : FIRST;
  }
  const wasOpen = (id: string) => setStored(LAST_KEY + workspace.id, id);

  /** The project whose name and goal are written; without an ID, a new one. */
  const editing = ref<{ id?: string } | null>(null);

  function put(project: Project) {
    const i = all.value.findIndex((p) => p.id === project.id);
    tell(i < 0 ? [...all.value, project] : all.value.with(i, project));
  }
  async function create(project: BodyOf<'POST /projects'>) {
    const made = await call('POST /projects', { body: project });
    put(made);
    return made.id;
  }
  async function change(id: string, to: BodyOf<'PATCH /projects/{project}'>) {
    put(await call('PATCH /projects/{project}', { project: projectNamed(id), body: id === FIRST && to.name === t('General', { as: 'project' }) ? { ...to, name: UNNAMED } : to }));
    if (to.closed && asked.value === id) show(ALL);
  }
  /** Has another member of the team lead a project. */
  const handOn = (id: string, person: string) => call('POST /projects/{project}/lead', { project: projectNamed(id), body: { person } });
  const take = (id: string, work: Work) => call('POST /projects/{project}/work', { project: projectNamed(id), body: work });

  return { all, loaded, open, closed, several, find, here, view, together, headOf, choices, show, shown, shows, forNew, nameOf, nameBeside, last, wasOpen, editing, tell, create, change, handOn, take };
});
