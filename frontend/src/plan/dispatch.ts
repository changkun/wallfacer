// Sends specs to the board as tasks. Asks first, and says afterwards which
// tasks there are now and which specs were refused, and why.
import { useRouter } from 'vue-router';
import { ApiError, naming } from '../api/client';
import type { SpecRefusal } from '../api/types';
import { fromServer, t, tn } from '../i18n';
import { quoted, sentences } from '../lib/format';
import { newTasks } from '../lib/links';
import { call } from '../stores/call';
import { useSpecStore, type Spec } from '../stores/specs';
import { useUiStore } from '../stores/ui';
import { reason, useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { nameOf } from './specStatus';
import { below } from './tree';

type Refused = SpecRefusal & { folder: string };

/** A sentence of the server about a spec, with its title before it, or its path when the list does not have it. */
export function aboutSpec(path: string, folder: string, sentence: string): string {
  const spec = useSpecStore().find(path, folder);
  return t('“{0}”: {1}', spec ? nameOf(spec) : path, sentence);
}

export function useDispatch() {
  const router = useRouter();
  const specs = useSpecStore();
  const ui = useUiStore();
  const dialog = useDialogStore();
  const toasts = useToastStore();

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
      ? t('This adds a task to the backlog.')
      : t('This adds {0} tasks to the backlog, one per spec.', leaves.length);
    const wait = open.length ? `\n\n${sentences(
      tn(open.length, 'It depends on {1}, which is not done and not dispatched.', 'It depends on {1}, which are not done and not dispatched.', quoted(open)),
      leaves.length === 1
        ? tn(open.length, 'The new task will not wait for it.', 'The new task will not wait for them.')
        : tn(open.length, 'The new tasks will not wait for it.', 'The new tasks will not wait for them.'),
    )}` : '';
    return {
      title: chosen.length === 1 ? t('Dispatch “{0}”?', nameOf(chosen[0])) : t('Dispatch {0} specs?', chosen.length),
      message: what + wait,
      confirmLabel: open.length ? t('Dispatch anyway') : t('Dispatch'),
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
      const { label, to } = newTasks(tasks);
      toasts.pushWithAction(tn(tasks.length, '{0} task created.', '{0} tasks created.'), label, () => { void router.push(to); }, { kind: 'success' });
    }
    if (refused.length) {
      void dialog.alert(
        refused.map((r) => aboutSpec(r.spec_path, r.folder, naming(fromServer(r.message), r.missing))).join('\n'),
        tasks.length ? tn(refused.length, '{0} spec was not dispatched', '{0} specs were not dispatched') : t('Nothing was dispatched'),
      );
    }
  }, { failed: t('Nothing was dispatched.') });

  /** Whether there are new tasks now. */
  async function dispatch(chosen: Spec[]): Promise<boolean> {
    if (!chosen.length || action.busy() || !(await dialog.confirm(question(chosen)))) return false;
    created = 0;
    await action.run(chosen);
    return created > 0;
  }

  return { dispatch, busy: () => action.busy() };
}
