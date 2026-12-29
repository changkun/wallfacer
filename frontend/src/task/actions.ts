// What a person can do with a task in its present state. The card, the open
// task and the search offer the same, ask the same questions and report the
// same way, from here.
import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import type { Task, TaskRecord, TaskStatus } from '../api/types';
import type { LookFile } from '../api/types.gen';
import { useBoardStore } from '../board/board';
import { CHECKOUT } from '../hooks/hooks';
import { canLeave, openPulls, waitsForHost } from '../landing/line';
import { useWay, type Way } from '../landing/way';
import { basename } from '../lib/paths';
import { excuse, orAnyway, type Excused } from '../rules/anyway';
import { useRulesStore } from '../rules/rules';
import { allows, LANDS } from '../rules/words';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { call, type BodyOf } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { Dropped, useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import type { MenuItem } from '../ui/AppMenu.vue';
import type { IconName } from '../ui/icons';
import { taskName, useDependencies } from './dependencies';
import { isCutOff, isStopping } from './notes';
import { landedIn, takenBackBy } from './takeBack';

export type TaskAction =
  | 'plan' | 'edit' | 'start' | 'stop' | 'resume' | 'test' | 'review' | 'done' | 'land' | 'sync' | 'retry' | 'to-backlog' | 'archive' | 'unarchive' | 'cancel' | 'delete'
  | 'restore' | 'hooks' | 'unqueue' | 'take-out' | 'take-back' | 'hand-over' | 'top';

/** What the person has said about an action before it is done. */
type Said = Excused<{ message?: string; criteria?: string; pull_request?: boolean; commit_changes?: boolean }>;

interface Named { label: string; icon: IconName; title: string; danger?: boolean }

/** To accept the work of a task is called what becomes of it, see named. */
export const TASK_ACTIONS: Record<Exclude<TaskAction, 'done'>, Named> = {
  plan: { label: 'Plan', icon: 'plan', title: 'Edit the prompt in a chat' },
  edit: { label: 'Edit', icon: 'edit', title: 'Edit the prompt and settings' },
  start: { label: 'Start', icon: 'play', title: 'Start an agent on this task' },
  stop: { label: 'Stop', icon: 'stop', title: 'End the turn and keep the changes' },
  resume: { label: 'Resume', icon: 'play', title: 'Continue the agent’s session' },
  test: { label: 'Test', icon: 'test', title: 'Test the result with an agent' },
  review: { label: 'Review', icon: 'review', title: 'Review the result with several agents' },
  land: { label: 'Bypass rule…', icon: 'shipping', title: 'Merge by the workspace’s setting instead of the organization’s rule' },
  hooks: { label: 'Allow hooks…', icon: 'file', title: 'Read what the repository runs, then allow it' },
  sync: { label: 'Sync', icon: 'refresh', title: 'Rebase on the base branch' },
  retry: { label: 'Retry', icon: 'restore', title: 'Start an agent on it again' },
  'to-backlog': { label: 'Move to backlog', icon: 'back', title: 'Edit it before it starts again' },
  archive: { label: 'Archive', icon: 'archive', title: 'Move it to the archive' },
  unarchive: { label: 'Unarchive', icon: 'restore', title: 'Move it back to the board' },
  restore: { label: 'Restore', icon: 'restore', title: 'Restore it from the trash' },
  top: { label: 'Move to top', icon: 'up', title: 'Move it to the top of the backlog' },
  unqueue: { label: 'Remove from queue', icon: 'back', title: 'Do not start it yet' },
  'take-out': { label: 'Remove from queue', icon: 'back', title: 'Do not merge it yet' },
  'take-back': { label: 'Revert', icon: 'back', title: 'Undo its changes with a new task' },
  'hand-over': { label: 'Hand over…', icon: 'team', title: 'Assign it to a teammate' },
  cancel: { label: 'Cancel', icon: 'close', title: 'End the task and discard its changes', danger: true },
  delete: { label: 'Delete', icon: 'trash', title: 'Move it to the trash', danger: true },
};

export const ACCEPT: Record<Way, Named> = {
  merge: { label: 'Merge', icon: 'merge', title: 'Commit the changes and merge them into the branch' },
  pull: { label: 'Create pull request', icon: 'pull', title: 'Commit the changes and open a pull request' },
  update: { label: 'Update pull request', icon: 'pull', title: 'Commit the changes and push them to the pull request' },
};

type State = Pick<TaskRecord, 'status' | 'archived' | 'kind' | 'session_id' | 'worktree_paths' | 'deleted_at' | 'failure_category' | 'last_test_result' | 'landing' | 'commit_hashes' | 'merges' | 'shared' | 'held_hooks' | 'queued_at'>;

/** Whether an agent has a working copy for the task, with changes that are nowhere else. */
export const hasWork = (task: Pick<Task, 'worktree_paths'>) => Object.keys(task.worktree_paths ?? {}).length > 0;

/** What a task leaves on GitHub when it ends here. */
function staysOpen(task: Pick<Task, 'pulls'>): string {
  const pulls = openPulls(task);
  return !pulls.length ? '' : pulls.length === 1 ? ` Its pull request ${pulls[0]} stays open on GitHub.` : ` Its pull requests ${pulls.join(' and ')} stay open on GitHub.`;
}

/** What others see of it when a task ends here that is on the board of a team. */
const seenEnding = (task: Pick<Task, 'shared'>) => (task.shared && !task.shared.left ? ' Your team sees it as cancelled. Hand it over instead to give it to a teammate.' : '');

/** Whether it waits for the hooks that come before its first turn. */
const isBeforeWork = (task: State) => task.held_hooks?.moment === CHECKOUT && !task.session_id;

/** In the order they are offered, the one that moves the task forward first. A routine is run and paused by controls of its own. */
export function actionsFor(task: State): TaskAction[] {
  if (task.deleted_at) return ['restore'];
  if (task.archived) return ['unarchive', 'delete'];
  // Somebody else goes on with it.
  if (task.kind === 'routine' || (task.shared?.left && !['done', 'cancelled'].includes(task.status))) return ['delete'];
  const resume = !!task.session_id && 'resume';
  const copy = hasWork(task);
  const undo = landedIn(task).length > 0 && 'take-back';
  const team = !!task.shared && 'hand-over';
  const offered: Record<TaskStatus, (TaskAction | false)[]> = {
    backlog: [task.queued_at ? 'unqueue' : 'start', 'plan', 'edit', 'top', team, 'delete'],
    in_progress: [!isStopping(task) && 'stop', team, 'cancel', 'delete'],
    committing: [canLeave(task) && 'take-out'],
    // Its agent has not begun.
    waiting: isBeforeWork(task) ? ['hooks', team, 'cancel', 'delete'] : [!!task.held_hooks && 'hooks', !waitsForHost(task) && 'done', !waitsForHost(task) && 'land', resume, 'test', !!task.session_id && 'review', copy && 'sync', team, 'cancel', 'delete'],
    failed: [resume, 'retry', 'to-backlog', copy && 'sync', team, 'cancel', 'delete'],
    done: [!!task.held_hooks && 'hooks', 'archive', undo, 'retry', 'to-backlog', 'delete'],
    cancelled: ['retry', 'to-backlog', 'archive', undo, 'delete'],
  };
  const main = mainActionFor(task);
  const all = offered[task.status].filter((a) => a !== false);
  return main ? [main, ...all.filter((a) => a !== main)] : all;
}

/** The steps of a task that is under way; a card shows them as buttons and keeps the rest in its menu. */
export const STEPS: ReadonlySet<TaskAction> = new Set<TaskAction>(['plan', 'hooks', 'start', 'resume', 'test', 'done', 'retry']);

/** The rare ones and those that destroy something, which an open task keeps in its menu. */
export const RARE: ReadonlySet<TaskAction> = new Set<TaskAction>(['top', 'to-backlog', 'sync', 'land', 'hand-over', 'take-back', 'cancel', 'delete']);

export function menuOf<A extends TaskAction>(ids: readonly A[], named: (id: A) => Named): MenuItem<A>[] {
  return ids.map((id, i) => {
    const { label, icon, danger } = named(id);
    return { id, label, icon, danger, separated: !!danger && !(i && named(ids[i - 1]).danger) };
  });
}

/** Whether its agent was ended in the middle of the work. A test that was stopped leaves the work as it was. */

/** The one that moves the task forward, which a card offers as a button. A task that is over needs none. */
export function mainActionFor(task: State): TaskAction | null {
  if (task.deleted_at) return 'restore';
  if (task.archived || task.kind === 'routine' || task.shared?.left) return null;
  switch (task.status) {
    case 'backlog': return task.queued_at ? null : 'start';
    case 'waiting': return task.held_hooks ? 'hooks' : isCutOff(task) && task.session_id ? 'resume' : waitsForHost(task) ? null : 'done';
    case 'failed': return task.session_id ? 'resume' : 'retry';
    case 'done': return task.held_hooks ? 'hooks' : null; // those for after the merge
    default: return null;
  }
}

export function useTaskActions() {
  const router = useRouter();
  const dialog = useDialogStore();
  const tasks = useTaskStore();
  const board = useBoardStore();
  const ui = useUiStore();
  const workspace = useOpenWorkspaceStore();
  const config = useConfigStore();
  const waitsFor = useDependencies();
  const rules = useRulesStore();
  const way = useWay();

  /** What an action is called for a task. */
  const named = (task: Parameters<typeof way>[0], what: TaskAction): Named => (what === 'done' ? ACCEPT[way(task)] : TASK_ACTIONS[what]);

  /** Whether a rule has the work land otherwise than the workspace has chosen, and has exceptions. */
  const landsByRule = (task: State) => {
    const { here } = rules;
    return !!here && allows(here.rules, 'land') && Object.keys(task.worktree_paths ?? {}).some((folder) => here.lands[folder]);
  };

  /** What the server needs to know, or null when the person changes their mind. */
  async function ask(task: Task, what: TaskAction): Promise<Said | null> {
    const agreed = async (question: Parameters<typeof dialog.confirm>[0]) => (await dialog.confirm(question) ? {} : null);
    switch (what) {
      case 'start': case 'retry': {
        // One that cannot be looked up counts as open, and the person decides.
        await Promise.all((task.depends_on ?? []).map((id) => tasks.load(id).catch(() => null)));
        const open = waitsFor(task).filter((d) => d.state !== 'done');
        if (!open.length) return {};
        return agreed({
          title: 'Start anyway?',
          message: `“${taskName(task)}” is blocked by unfinished tasks: ${open.map((d) => `“${d.name}”`).join(', ')}.`,
          confirmLabel: 'Start anyway',
        });
      }
      case 'test': {
        const criteria = await dialog.prompt({
          title: 'Test the result',
          message: 'What should be checked? Leave empty for a general test.',
          initial: task.criteria, placeholder: 'All unit tests pass', confirmLabel: 'Test',
        });
        if (criteria === null) return null;
        return criteria.trim() ? { criteria: criteria.trim() } : {};
      }
      case 'done': {
        if (task.landing?.stop?.problem !== 'message') return {};
        const message = await dialog.prompt({
          title: 'Commit message', message: 'The agent could not write one. Leave empty to try again.', placeholder: 'Fix the weekly total', confirmLabel: named(task, 'done').label,
        });
        return message === null ? null : { message: message.trim() };
      }
      case 'land': {
        const { organization, rules: { land } } = rules.here!;
        const said = await excuse('land', 'Bypass this rule?', `In ${organization}, changes are merged ${LANDS[land!]}.`);
        return said && { anyway: [said] };
      }
      case 'take-back': return agreed({
        title: 'Revert this task?',
        message: `A new task reverts the changes of “${taskName(task)}” in ${landedIn(task).map(basename).join(' and ')}. Later changes are kept.`,
        confirmLabel: 'Revert',
      });
      case 'cancel': return agreed({
        title: 'Cancel this task?',
        message: (hasWork(task)
          ? `The agent’s changes for “${taskName(task)}” will be discarded.`
          : `No agent will work on “${taskName(task)}”.`) + staysOpen(task) + seenEnding(task),
        confirmLabel: 'Cancel task', cancelLabel: 'Keep task', danger: true,
      });
      case 'delete':
        // The trash keeps the task, not its working copy.
        if (task.status === 'done' || task.status === 'cancelled' || !(hasWork(task) || seenEnding(task))) return {};
        return agreed({
          title: 'Delete this task?',
          message: `“${taskName(task)}” moves to the trash.${hasWork(task) ? ' The agent’s changes will be discarded.' : ''}${staysOpen(task)}${seenEnding(task)}`,
          confirmLabel: 'Delete', cancelLabel: 'Keep', danger: true,
        });
      default: return {};
    }
  }

  /** Accepts the work, or shows what the person looks at before it is accepted. */
  async function accept(task: Task, body: Excused<{ message?: string; pull_request?: boolean; commit_changes?: boolean }>): Promise<void> {
    await orAnyway(async (b) => {
      try {
        await call('POST /tasks/{id}/done', { id: task.id, body: b });
      } catch (e) {
        if (!(e instanceof ApiError && e.code === 'task_look_first')) throw e;
        ui.lookFirst = { task: task.id, files: e.details.files as LookFile[], body: b };
      }
    }, body);
  }

  const shown = (task: Task, body: BodyOf<'PATCH /tasks/{id}'>) => tasks.send(task.id, call('PATCH /tasks/{id}', { id: task.id, body }));
  const perform = async (task: Task, what: TaskAction, said: Said): Promise<unknown> => {
    switch (what) {
      case 'plan': return router.push({ path: '/plan', query: { task: task.id } });
      case 'edit':
        ui.editTaskId = task.id;
        return undefined;
      case 'hooks':
        ui.openHooks(workspace.id, task.held_hooks!.folder);
        return undefined;
      case 'hand-over':
        ui.handOverTaskId = task.id;
        return undefined;
      case 'restore': return shown(task, { deleted: false });
      // One that is over goes back to the backlog, and starts from there.
      case 'start': case 'retry': return shown(task, { status: 'in_progress' });
      case 'to-backlog': case 'unqueue': return shown(task, { status: 'backlog' });
      case 'cancel': return shown(task, { status: 'cancelled' });
      case 'archive': return shown(task, { archived: true });
      case 'unarchive': return shown(task, { archived: false });
      case 'delete':
        await call('DELETE /tasks/{id}', { id: task.id });
        return tasks.remove(task.id);
      case 'top':
        // The board says itself why it was not moved.
        if (!await board.moveToTop(task.id)) throw new Dropped();
        return undefined;
      case 'stop': return call('POST /tasks/{id}/stop', { id: task.id, body: { wait: true } });
      case 'done': case 'land': return accept(task, said);
      case 'take-back': {
        const made = await call('POST /tasks/{id}/take-back', { id: task.id });
        tasks.put(made);
        return made;
      }
      case 'test': return call('POST /tasks/{id}/test', { id: task.id, body: said });
      default: return call(`POST /tasks/{id}/${what}`, { id: task.id });
    }
  };
  const options = {
    failed: (_: Task, what: TaskAction) => (what === 'start' || what === 'retry' ? 'The task was not started.' : 'The task was not changed.'),
    key: (task: Task) => task.id,
  };
  // What takes the task out of sight says where it went, and can be taken back.
  const away = useAction(perform, {
    ...options,
    done: (_, task, what) => `“${taskName(task)}” was ${what === 'archive' ? 'archived' : 'moved to the trash'}.`,
    undo: (_, task, what) => shown(task, what === 'archive' ? { archived: false } : { deleted: false }),
  });
  const here = useAction(perform, {
    ...options,
    done: (answer, task, what) => {
      if (what === 'review') return 'Review started. It takes a few minutes.';
      if (what !== 'take-back') return '';
      return (answer as Task).status === 'committing' ? `Reverting “${taskName(task)}”.` : `Later work changed the same files, so an agent is reverting “${taskName(task)}”.`;
    },
  });

  /** What can be done with the task on this computer. */
  const offered = (task: State & Pick<Task, 'id'>) => actionsFor(task).filter((a) => {
    if (a === 'land') return landsByRule(task);
    if (a === 'top') return board.canMoveUp(task.id);
    if (a === 'take-back') return !takenBackBy(task, tasks.takingBack);
    return a !== 'review' || config.server?.review_supported !== false;
  });
  const busy = (task: Pick<Task, 'id'>) => away.busy(task.id) || here.busy(task.id);

  /** Answers whether it was done. The server is told more of it, if there is more to say. */
  async function run(task: Task, what: TaskAction, more: Said = {}): Promise<boolean> {
    if (busy(task)) return false;
    const said = await ask(task, what);
    if (said === null) return false;
    return (what === 'archive' || what === 'delete' ? away : here).run(task, what, { ...said, ...more });
  }

  return { run, busy, offered, named, menu: (task: Task, ids: readonly TaskAction[]) => menuOf(ids, (id) => named(task, id)) };
}
