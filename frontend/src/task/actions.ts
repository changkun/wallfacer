// What a person can do with a task in its present state. The card, the open
// task and the search offer the same, ask the same questions and report the
// same way, from here.
import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import type { Task, TaskRecord, TaskStatus } from '../api/types';
import type { LandingStop, LookFile, ReviewMethod, RuleLand } from '../api/types.gen';
import { useBoardStore } from '../board/board';
import { CHECKOUT } from '../hooks/hooks';
import { REVIEWS, usualReview } from '../hooks/review';
import { t } from '../i18n';
import { asksToLook, canLeave, waitsForHost } from '../landing/line';
import { openPulls } from '../landing/pulls';
import { useWay, type Way } from '../landing/way';
import { listed, sentences } from '../lib/format';
import { hookFileLink } from '../lib/links';
import { basename } from '../lib/paths';
import { isOver } from '../lib/taskStatus';
import { excuse, orAnyway, type Excused } from '../rules/anyway';
import { useRoutineActions } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { allows } from '../rules/words';
import { call, type BodyOf } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { Dropped, useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import type { MenuItem } from '../ui/AppMenu.vue';
import type { IconName } from '../ui/icons';
import { taskName, useDependencies } from './dependencies';
import { isCutOff, isRefused, isStopping, leavesOpen } from './notes';
import { pause } from './messages';
import { hasOpenParts, isPart } from './parts';
import { startOf } from './state';
import { landedIn, takenBackBy } from './takeBack';

export type TaskAction =
  | 'plan' | 'edit' | 'start' | 'stop' | 'stop-part' | 'resume' | 'review' | 'done' | 'land' | 'sync' | 'retry' | 'to-backlog' | 'archive' | 'unarchive' | 'cancel' | 'delete'
  | 'restore' | 'hooks' | 'unqueue' | 'take-out' | 'take-back' | 'hand-over' | 'top'
  | 'run-now' | 'pause' | 'unpause';

/** What the person has said about an action before it is done. */
type Said = Excused<{ message?: string; pull_request?: boolean; commit_changes?: boolean; review?: ReviewMethod }>;

interface Named { label: string; icon: IconName; /** What the word leaves open. */ title?: string; danger?: boolean; /** It merges, or opens a pull request, and is green. */ merges?: true }

/** To accept the work of a task is called what becomes of it, see named. */
export const TASK_ACTIONS: Record<Exclude<TaskAction, 'done'>, Named> = {
  plan: { label: t('Plan'), icon: 'plan', title: t('Edit in chat') },
  edit: { label: t('Edit'), icon: 'edit' },
  start: { label: t('Start'), icon: 'play' },
  stop: { label: t('Stop'), icon: 'stop', title: t('Changes are kept') },
  'stop-part': { label: t('Stop part'), icon: 'stop', danger: true },
  resume: { label: t('Resume'), icon: 'play' },
  review: { label: t('Review'), icon: 'review', title: t('Agent review') },
  land: { label: t('Bypass…'), icon: 'shipping', title: t('Merge despite the organization’s rule') },
  hooks: { label: t('Allow…'), icon: 'file', title: t('Allow hooks') },
  sync: { label: t('Sync'), icon: 'refresh', title: t('Rebase on the base branch') },
  retry: { label: t('Retry'), icon: 'restore', title: t('Start over') },
  'to-backlog': { label: t('To backlog'), icon: 'back' },
  archive: { label: t('Archive'), icon: 'archive' },
  unarchive: { label: t('Unarchive'), icon: 'restore' },
  restore: { label: t('Restore'), icon: 'restore' },
  top: { label: t('To top'), icon: 'up' },
  unqueue: { label: t('Leave queue'), icon: 'back' },
  'take-out': { label: t('Leave queue'), icon: 'back' },
  'take-back': { label: t('Revert'), icon: 'back' },
  'hand-over': { label: t('Assign…'), icon: 'team' },
  'run-now': { label: t('Run'), icon: 'play', title: t('Run now') },
  pause: { label: t('Pause'), icon: 'pause' },
  unpause: { label: t('Resume'), icon: 'routines' },
  cancel: { label: t('Cancel'), icon: 'close', danger: true },
  delete: { label: t('Delete'), icon: 'trash', danger: true },
};

export const ACCEPT: Record<Way, Named> = {
  merge: { label: t('Merge'), icon: 'merge', title: t('Commit and merge'), merges: true },
  pull: { label: t('Create pull request'), icon: 'pull', merges: true },
  update: { label: t('Update pull request'), icon: 'pull', merges: true },
};

/** What it is called for a task whose agent has changed no file. */
const CLOSE: Named = { label: t('Done', { as: 'action' }), icon: 'check', title: t('No changes') };

/** What it is called once the way to the branch was stopped. */
const AGAIN: Record<Way, string> = { merge: t('Retry merge'), pull: t('Retry'), update: t('Retry') };

type State = Pick<TaskRecord, 'status' | 'archived' | 'kind' | 'session_id' | 'worktree_paths' | 'deleted_at' | 'failure_category' | 'steps' | 'landing' | 'commit_hashes' | 'merges' | 'shared' | 'held_hooks' | 'queued_at' | 'starts_when_ready' | 'hooks' | 'asked' | 'routine_enabled' | 'evidence' | 'result' | 'inbox' | 'alone' | 'syncs' | 'parts'>;

/** Whether an agent has a working copy for the task, with changes that are nowhere else. */
export const hasWork = (task: Pick<Task, 'worktree_paths'>) => Object.keys(task.worktree_paths ?? {}).length > 0;

/** What a task leaves on GitHub when it ends here. */
function staysOpen(task: Pick<Task, 'pulls'>): string {
  const pulls = openPulls(task);
  if (!pulls.length) return '';
  return pulls.length === 1 ? t('Its pull request {0} stays open on GitHub.', pulls[0]) : t('Its pull requests {0} stay open on GitHub.', listed(pulls));
}

/** What others see of it when a task ends here that is on the board of a team. */
const seenEnding = (task: Pick<Task, 'shared'>) => (task.shared && !task.shared.left ? t('Your team sees it as cancelled. Assign it to a teammate instead.') : '');

/** What a rule of an organization asks for, where a person wants it otherwise. */
const RULED: Record<RuleLand, (organization: string) => string> = {
  pull: (organization) => t('In {0}, changes are merged by pull request.', organization),
  pull_merged: (organization) => t('In {0}, changes are merged by a person in a pull request.', organization),
  push: (organization) => t('In {0}, changes are merged by direct push.', organization),
};

/** Whether it waits for the hooks that come before its first turn. */
const isBeforeWork = (task: State) => task.held_hooks?.moment === CHECKOUT && !task.session_id;

/** In the order they are offered, the one that moves the task forward first. For turnsAlone see mainActionFor. */
function actionsFor(task: State, turnsAlone: number): TaskAction[] {
  if (task.deleted_at) return ['restore'];
  if (task.archived) return ['unarchive', 'delete'];
  if (isPart(task)) return isOver(task) || task.status === 'committing' ? [] : ['stop-part'];
  if (task.kind === 'routine') return ['run-now', task.routine_enabled ? 'pause' : 'unpause', 'edit', 'top', 'delete'];
  // Somebody else goes on with it.
  if (task.shared?.left && !isOver(task)) return ['delete'];
  const resume = !!task.session_id && 'resume';
  const copy = hasWork(task);
  // Work of which a part is open is not finished: it is not checked, synced or merged.
  const whole = !hasOpenParts(task);
  // One that syncs its branch itself does that when it is merged.
  const sync = whole && copy && !task.syncs && 'sync';
  const accepts = whole && !waitsForHost(task);
  // Its parts go on although its own agent does not.
  const stop = !!task.parts?.going && 'stop';
  const undo = landedIn(task).length > 0 && 'take-back';
  const team = !!task.shared && 'hand-over';
  const offered: Record<TaskStatus, (TaskAction | false)[]> = {
    backlog: [startOf(task) ? 'unqueue' : 'start', 'plan', 'edit', 'top', team, 'delete'],
    in_progress: [!isStopping(task) && 'stop', team, 'cancel', 'delete'],
    committing: [canLeave(task) && 'take-out'],
    // Its agent has not begun.
    waiting: isBeforeWork(task) ? ['hooks', team, 'cancel', 'delete'] : [!!task.held_hooks && 'hooks', accepts && 'done', accepts && 'land', resume, whole && copy && 'review', sync, team, 'cancel', 'delete'],
    failed: [resume, stop, 'retry', 'to-backlog', sync, team, 'cancel', 'delete'],
    done: ['archive', undo, 'retry', 'to-backlog', 'delete'],
    cancelled: ['retry', 'to-backlog', 'archive', undo, 'delete'],
  };
  // Work that was refused, or is not finished, is worked on again rather than merged.
  const first = mainActionFor(task, turnsAlone) ?? ((isRefused(task) || !!pause(task, turnsAlone)) && resume);
  const all = offered[task.status].filter((a) => a !== false);
  return first ? [first, ...all.filter((a) => a !== first)] : all;
}

/** The steps of a task that is under way, which the search offers. */
export const STEPS: ReadonlySet<TaskAction> = new Set<TaskAction>(['plan', 'hooks', 'start', 'resume', 'review', 'done', 'retry']);

/** The rare ones and those that destroy something, which an open task keeps in its menu. */
export const RARE: ReadonlySet<TaskAction> = new Set<TaskAction>(['top', 'to-backlog', 'sync', 'land', 'hand-over', 'take-back', 'cancel', 'delete']);

export function menuOf<A extends TaskAction>(ids: readonly A[], named: (id: A) => Named): MenuItem<A>[] {
  return ids.map((id, i) => {
    const { label, icon, danger } = named(id);
    return { id, label, icon, danger, separated: !!danger && !(i && named(ids[i - 1]).danger) };
  });
}

/**
 * The one that moves the task forward, which its card and its page offer as the main button. A
 * task that is over needs none, and work that leaves something open has none that is right in
 * most cases. After turnsAlone turns without a person a task of the workspace waits for one.
 */
function mainActionFor(task: State, turnsAlone: number): TaskAction | null {
  if (task.deleted_at) return 'restore';
  if (task.archived || task.kind === 'routine' || isPart(task) || task.shared?.left) return null;
  switch (task.status) {
    case 'backlog': return startOf(task) ? null : 'start';
    case 'waiting': return task.held_hooks ? 'hooks' : isCutOff(task) && task.session_id ? 'resume' : hasOpenParts(task) || waitsForHost(task) || leavesOpen(task, turnsAlone) ? null : 'done';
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
  const waitsFor = useDependencies();
  const rules = useRulesStore();
  const way = useWay();
  const routines = useRoutineActions();

  type Ended = Parameters<typeof way>[0] & Pick<Task, 'unchanged'>;
  const accepting = (task: Ended) => (task.unchanged ? CLOSE : ACCEPT[way(task)]);
  /** What an action is called for a task. */
  const named = (task: Ended, what: TaskAction): Named => (what === 'done' ? accepting(task) : TASK_ACTIONS[what]);

  /** What accepting is called beside the reason why the last time was not enough. */
  function acceptAgain(task: Ended, stop: LandingStop) {
    const { label, title = label, merges } = accepting(task);
    return { label: asksToLook(stop) ? label : task.unchanged ? t('Retry') : AGAIN[way(task)], title, merges };
  }

  const turnsAlone = () => workspace.state?.workspace.turns_alone ?? 0;
  /** Why its agent does not go on by itself, or nothing. */
  const pauseOf = (task: Parameters<typeof pause>[0]) => pause(task, turnsAlone());
  const main = (task: State) => mainActionFor(task, turnsAlone());
  /** The one button of its card: work without a changed file can be closed there, whatever its agent asks at the end. */
  const onCard = (task: State & Pick<Task, 'id' | 'unchanged'>) => main(task) ?? (task.unchanged && offered(task).includes('done') ? 'done' : null);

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
          title: t('Start anyway?'),
          message: t('“{0}” is blocked by unfinished tasks: {1}.', taskName(task), open.map((d) => `“${d.name}”`).join(t(', '))),
          confirmLabel: t('Start'),
        });
      }
      case 'done': {
        if (task.landing?.stop?.problem !== 'message') return {};
        const message = await dialog.prompt({
          title: t('Commit message'), message: t('The agent could not write one. Leave empty to try again.'), placeholder: t('Fix the weekly total'), confirmLabel: named(task, 'done').label, merges: true,
        });
        return message === null ? null : { message: message.trim() };
      }
      case 'land': {
        const { organization, rules: { land } } = rules.here!;
        const said = await excuse('land', t('Bypass rule?'), RULED[land!](organization));
        return said && { anyway: [said] };
      }
      case 'take-back': return agreed({
        title: t('Revert task?'),
        message: t('A new task reverts the changes of “{0}” in {1}. Later changes are kept.', taskName(task), listed(landedIn(task).map(basename))),
        confirmLabel: t('Revert'),
      });
      case 'cancel': return agreed({
        title: t('Cancel task?'),
        message: sentences(
          hasWork(task) ? t('The agent’s changes for “{0}” will be discarded.', taskName(task)) : t('No agent will work on “{0}”.', taskName(task)),
          staysOpen(task), seenEnding(task),
        ),
        confirmLabel: t('Cancel task'), cancelLabel: t('Keep'), danger: true,
      });
      case 'stop-part': return agreed({
        title: t('Stop part?'),
        message: hasWork(task) ? t('The agent’s changes for “{0}” will be discarded.', taskName(task)) : t('No agent will work on “{0}”.', taskName(task)),
        confirmLabel: t('Stop part'), cancelLabel: t('Keep'), danger: true,
      });
      case 'delete':
        // The trash keeps the task, not its working copy.
        if (isOver(task) || !(hasWork(task) || seenEnding(task))) return {};
        return agreed({
          title: t('Delete task?'),
          message: sentences(t('“{0}” moves to the trash.', taskName(task)), hasWork(task) ? t('The agent’s changes will be discarded.') : '', staysOpen(task), seenEnding(task)),
          confirmLabel: t('Delete'), danger: true,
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
  const perform = async (task: Task, what: Exclude<TaskAction, 'run-now' | 'pause' | 'unpause'>, said: Said): Promise<unknown> => {
    switch (what) {
      case 'plan': return router.push({ path: '/plan', query: { task: task.id } });
      case 'edit':
        ui.editTaskId = task.id;
        return undefined;
      case 'hooks': return router.push(hookFileLink(task.held_hooks!.folder));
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
      case 'stop': case 'stop-part': return call('POST /tasks/{id}/stop', { id: task.id, body: { wait: true } });
      case 'done': case 'land': return accept(task, said);
      case 'take-back': {
        const made = await call('POST /tasks/{id}/take-back', { id: task.id });
        tasks.put(made);
        return made;
      }
      case 'review': return call('POST /tasks/{id}/hooks', { id: task.id, body: { review: said.review ?? reviewOf(task) } });
      default: return call(`POST /tasks/{id}/${what}`, { id: task.id });
    }
  };
  const options = {
    failed: (_: Task, what: TaskAction) => (what === 'start' || what === 'retry' ? t('The task was not started.') : t('The task was not changed.')),
    key: (task: Task) => task.id,
  };
  // What takes the task out of sight says where it went, and can be taken back.
  const away = useAction(perform, {
    ...options,
    done: (_, task, what) => (what === 'archive' ? t('“{0}” was archived.', taskName(task)) : t('“{0}” was moved to the trash.', taskName(task))),
    undo: (_, task, what) => shown(task, what === 'archive' ? { archived: false } : { deleted: false }),
  });
  const here = useAction(perform, {
    ...options,
    done: (answer, task, what) => {
      if (what !== 'take-back') return '';
      return (answer as Task).status === 'committing' ? t('Reverting “{0}”.', taskName(task)) : t('Later work changed the same files, so an agent is reverting “{0}”.', taskName(task));
    },
  });

  /** What can be done with the task on this computer. */
  const offered = (task: State & Pick<Task, 'id'>) => actionsFor(task, turnsAlone()).filter((a) => {
    if (a === 'land') return landsByRule(task);
    if (a === 'top') return board.canMoveUp(task.id);
    if (a === 'take-back') return !takenBackBy(task, tasks.takingBack);
    return true;
  });
  const reviewOf = (task: Pick<Task, 'worktree_paths'>) => usualReview(workspace.state?.workspace, Object.keys(task.worktree_paths ?? {}));
  /** What becomes of a task that is given to a review, as the workspace has set it. */
  const reviewHint = (task: Pick<Task, 'worktree_paths'>) => REVIEWS.find(({ method }) => method === reviewOf(task))!.title;
  /** The other ways to have a task reviewed than the one that is set. */
  const otherReviews = (task: Pick<Task, 'worktree_paths'>): MenuItem<ReviewMethod>[] => REVIEWS
    .filter(({ method }) => method !== reviewOf(task))
    .map(({ method, label, title }) => ({ id: method, label, hint: title }));
  const busy = (task: Pick<Task, 'id'>) => away.busy(task.id) || here.busy(task.id) || routines.busy(task);

  /** Answers whether it was done. The server is told more of it, if there is more to say. */
  async function run(task: Task, what: TaskAction, more: Said = {}): Promise<boolean> {
    if (busy(task)) return false;
    // These say themselves what came of them.
    if (what === 'run-now') return routines.runNow(task);
    if (what === 'pause' || what === 'unpause') return routines.schedule(task, { enabled: what === 'unpause' });
    const said = await ask(task, what);
    if (said === null) return false;
    return (what === 'archive' || what === 'delete' ? away : here).run(task, what, { ...said, ...more });
  }

  return { run, busy, main, onCard, offered, named, acceptAgain, pauseOf, reviewHint, otherReviews, menu: (task: Task, ids: readonly TaskAction[]) => menuOf(ids, (id) => named(task, id)) };
}
