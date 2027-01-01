// The open projects as the navigation lists them, each with what it has to say.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import type { Project } from '../api/types';
import { useChatStore } from '../chat/chats';
import { t } from '../i18n';
import { useInboxStore } from '../inbox/inbox';
import { projectOf } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkNow } from '../task/now';
import type { PageSign } from '../ui/pageSign';
import { FIRST, useProjectsStore } from './projects';
import { useUnusedProjects } from './unused';

export interface ProjectRow {
  project: Project;
  /** How much in it waits for the person, or that something runs. */
  sign?: PageSign;
  /** Its page is on screen. */
  current: boolean;
}

/** One number at most: what runs has a mark only where nothing waits. */
function signOf(waits: number, runs: number): PageSign | undefined {
  const text = [waits && t('{0} waiting', waits), runs && t('{0} running', runs)].filter(Boolean).join(t(', '));
  return text ? { text, ...(waits ? { count: waits } : { runs: true }) } : undefined;
}

export function useProjectRows() {
  const projects = useProjectsStore();
  const chats = useChatStore();
  const inbox = useInboxStore();
  const workspace = useOpenWorkspaceStore();
  const { atWork } = useWorkNow();
  const unused = useUnusedProjects();
  const route = useRoute();

  const waitsIn = (id: string) => inbox.items.filter((item) => item.workspace === workspace.id && item.project?.id === id).length;
  const runsIn = (id: string) => (
    atWork.value.filter((t) => (t.project ?? FIRST) === id).length + chats.chats.filter((c) => (c.project ?? FIRST) === id && chats.isAnswering(c.id)).length);
  /** The first one is for what is in no other, and comes last. */
  const rows = computed(() => [...projects.open.filter((p) => p.id !== FIRST), ...projects.open.filter((p) => p.id === FIRST)]
    .map((project): ProjectRow => ({ project, sign: signOf(waitsIn(project.id), runsIn(project.id)), current: projectOf(route.path) === project.id })));
  const isPutAway = (row: ProjectRow) => !row.sign && unused.value.includes(row.project.id);
  return {
    listed: computed(() => rows.value.filter((r) => !isPutAway(r))),
    /** Those that nobody has used for long. */
    others: computed(() => rows.value.filter(isPutAway)),
  };
}
