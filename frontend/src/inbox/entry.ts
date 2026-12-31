// What is known of one thing in the Inbox, as a row and as a card.
import { computed } from 'vue';
import type { InboxItem } from '../api/types.gen';
import { t } from '../i18n';
import { named, useProjectsStore } from '../projects/projects';
import { useOpenPage } from '../stores/openPage';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import type { Note } from '../task/notes';
import { needsPerson, reasonOf } from '../task/now';
import { useAction } from '../ui/action';
import { reasonIn, titleOf } from './said';

export interface Entry { item: InboxItem; now: number }

export function useEntry(props: Entry) {
  const projects = useProjectsStore();
  const tasks = useTaskStore();
  const workspaces = useWorkspacesStore();

  const isHere = computed(() => workspaces.isActive(props.item.workspace));
  /** The stream has that of the open workspace sooner than the Inbox. */
  const task = computed(() => props.item.task && ((isHere.value && tasks.find(props.item.task.id)) || props.item.task));

  const turnsAlone = computed(() => workspaces.workspaces.find((w) => w.id === props.item.workspace)?.turns_alone ?? 0);
  /** Of a task that waits it is what its card says. Another can be here for what came after its merge. */
  const why = computed<Pick<Note, 'text' | 'title' | 'tone'>>(() => (task.value && needsPerson(task.value) ? reasonOf(task.value, props.now, turnsAlone.value) : { text: props.item.kind === 'message' ? props.item.why : reasonIn(props.item.why), tone: 'neutral' }));

  const title = computed(() => titleOf(props.item));
  /** The first project of a workspace has no ID, and is named where there are others. */
  const project = computed(() => { const of = props.item.project; return of && (of.id || (isHere.value && projects.several)) ? named(of) : undefined; });
  const workspace = computed(() => (workspaces.workspaces.length > 1 ? workspaces.nameOf(props.item.workspace) : ''));

  const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
  const open = () => opening.run(props.item.path, props.item.workspace);
  /** An issue has its page at the tracker. */
  const outside = computed(() => (props.item.kind === 'issue' && props.item.event?.url) || undefined);
  return { isHere, task, title, why, project, workspace, open, outside };
}
