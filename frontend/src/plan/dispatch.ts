// Sends specs to the board as tasks. Asks first, and says afterwards which
// tasks there are now and which specs were refused, and why.
import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import type { SpecRefusal } from '../api/types';
import { plural } from '../lib/format';
import { BOARD, taskLink } from '../lib/links';
import { call } from '../stores/call';
import { useSpecStore, type Spec } from '../stores/specs';
import { useUiStore } from '../stores/ui';
import { reason, useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { nameOf } from './specStatus';
import { below } from './tree';

type Refused = SpecRefusal & { folder: string };

const quoted = (names: string[]) => names.map((n) => `“${n}”`);
/** "“A”, “B” and “C”" */
export function listed(names: string[]): string {
  const all = quoted(names);
  return all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`;
}

export function useDispatch() {
  const router = useRouter();
  const specs = useSpecStore();
  const ui = useUiStore();
  const dialog = useDialogStore();
  const toasts = useToastStore();

  const titleAt = (path: string, folder: string) => {
    const spec = specs.find(path, folder);
    return spec ? nameOf(spec) : path;
  };
  /** The specs that become tasks: a parent stands for the leaves below it. */
  const leavesOf = (chosen: Spec[]) => [...new Set(chosen.flatMap((s) => (s.is_leaf ? [s] : below(specs.tree, s).filter((b) => b.is_leaf))))];

  function question(chosen: Spec[]) {
    const leaves = leavesOf(chosen);
    const included = new Set([...chosen, ...leaves]);
    const open = [...new Set(chosen.flatMap((s) => s.blocked_by.flatMap((path) => {
      const on = specs.find(path, s.workspace);
      return on && !included.has(on) ? [nameOf(on)] : [];
    })))];
    const what = leaves.length === 1
      ? 'It becomes a task in the backlog of the board.'
      : `${chosen.length === 1 ? 'Each spec below it becomes a task' : 'Each becomes a task'}, ${leaves.length} in all, in the backlog of the board.`;
    const wait = open.length
      ? `\n\n${listed(open)} ${open.length === 1 ? 'has to come first, but is not done and has no task' : 'have to come first, but are not done and have no tasks'}. The new ${leaves.length === 1 ? 'task' : 'tasks'} will not wait for ${open.length === 1 ? 'it' : 'them'}.`
      : '';
    return {
      title: chosen.length === 1 ? `Dispatch “${nameOf(chosen[0])}”?` : `Dispatch ${chosen.length} specs?`,
      message: what + wait,
      confirmLabel: open.length ? 'Dispatch anyway' : 'Dispatch',
    };
  }

  /** One request for each folder, since a request is about one. */
  async function send(chosen: Spec[]) {
    const tasks: string[] = [];
    const refused: Refused[] = [];
    for (const folder of new Set(chosen.map((s) => s.workspace))) {
      const paths = chosen.filter((s) => s.workspace === folder).map((s) => s.path);
      try {
        const answer = await call('POST /specs/transition', { body: { action: 'dispatch', workspace: folder, paths, run: false } });
        if (!('dispatched' in answer)) continue; // The route answers other actions in other ways.
        tasks.push(...answer.dispatched.map((d) => d.task_id));
        refused.push(...answer.errors.map((e) => ({ ...e, folder })));
      } catch (e) {
        const each = e instanceof ApiError ? e.details.errors as SpecRefusal[] | undefined : undefined;
        if (!each?.length && !tasks.length) throw e;
        refused.push(...(each ?? paths.map((path) => ({ spec_path: path, code: '', message: reason(e) }))).map((r) => ({ ...r, folder })));
      }
    }
    return { tasks, refused };
  }

  let created = 0;
  const action = useAction(async (chosen: Spec[]) => {
    const { tasks, refused } = await send(chosen);
    created = tasks.length;
    void specs.fetchTree();
    ui.markDispatched(tasks);
    if (tasks.length) {
      const [label, to] = tasks.length === 1 ? ['Open task', taskLink(tasks[0])] : ['Show on the board', { path: BOARD }];
      toasts.pushWithAction(`${plural(tasks.length, 'task')} created.`, label, () => { void router.push(to); }, { kind: 'success' });
    }
    if (refused.length) {
      void dialog.alert(
        refused.map((r) => `“${titleAt(r.spec_path, r.folder)}”: ${r.message}`).join('\n'),
        tasks.length ? `${plural(refused.length, 'spec')} ${refused.length === 1 ? 'was' : 'were'} not dispatched` : 'Nothing was dispatched',
      );
    }
  }, { failed: 'Nothing was dispatched.' });

  /** Whether there are new tasks now. */
  async function dispatch(chosen: Spec[]): Promise<boolean> {
    if (!chosen.length || action.busy() || !(await dialog.confirm(question(chosen)))) return false;
    created = 0;
    await action.run(chosen);
    return created > 0;
  }

  return { dispatch, busy: () => action.busy() };
}
