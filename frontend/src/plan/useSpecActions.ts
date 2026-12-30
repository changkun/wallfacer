// What a person can do with the spec that is open. The server decides whether
// it is allowed, writes the file and commits it.
import { ApiError, withNames } from '../api/client';
import { useChatWindowStore } from '../chat/chatWindow';
import { t, tn } from '../i18n';
import { quoted } from '../lib/format';
import { call } from '../stores/call';
import { useSpecStore, type Spec } from '../stores/specs';
import { reason, useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { aboutSpec, useDispatch } from './dispatch';
import { nameOf } from './specStatus';
import { below } from './tree';

type Verb = 'validate' | 'stale' | 'unstale' | 'dismiss-stale' | 'force-complete' | 'migrate' | 'archive' | 'unarchive';

/** Changes one spec, and shows the change without waiting for the stream. */
export async function transition(verb: Verb, spec: Pick<Spec, 'path' | 'workspace'>): Promise<void> {
  try {
    await call('POST /specs/transition', { body: { action: verb, workspace: spec.workspace, path: spec.path } });
  } catch (e) {
    const other = e instanceof ApiError ? e.details.spec_path : undefined;
    if (typeof other === 'string' && other !== spec.path) throw new Error(aboutSpec(other, spec.workspace, reason(e)));
    throw withNames(e, 'missing');
  }
  await useSpecStore().fetchTree();
}

export function useSpecActions() {
  const specs = useSpecStore();
  const dialog = useDialogStore();
  const chat = useChatWindowStore();
  const dispatching = useDispatch();

  const simple = (verb: Verb, failed: string, done?: string) => useAction((spec: Spec) => transition(verb, spec), { failed, done });
  const validate = simple('validate', t('The spec was not validated.'));
  // A complete spec is outdated in between: there is no other way back to a draft.
  const reopen = useAction(async (spec: Spec) => {
    if (spec.spec.status === 'complete') await transition('stale', spec);
    await transition('unstale', spec);
    await specs.findStale();
  }, { failed: t('The spec was not reopened.') });
  const addHeader = simple('migrate', t('The spec header was not added.'), t('Header added. The spec is a draft.'));
  const complete = simple('force-complete', t('The spec was not marked as complete.'));

  const keepAsIs = useAction(async (spec: Spec) => {
    await transition('dismiss-stale', spec);
    await specs.findStale();
  }, { failed: t('The spec was not updated.') });

  const archive = useAction((spec: Spec) => transition('archive', spec), {
    failed: t('The spec was not archived.'),
    done: (_result, spec) => t('“{0}” was archived.', nameOf(spec)),
    undo: (_result, spec) => transition('unarchive', spec),
  });
  const unarchive = useAction((spec: Spec) => transition('unarchive', spec), {
    failed: t('The spec was not unarchived.'),
    done: (_result, spec) => t('“{0}” was unarchived.', nameOf(spec)),
    undo: (_result, spec) => transition('archive', spec),
  });

  const undispatch = useAction(async (spec: Spec) => {
    await call('POST /specs/transition', { body: { action: 'undispatch', workspace: spec.workspace, paths: [spec.path] } });
    await specs.fetchTree();
  }, { failed: t('The spec was not undispatched.') });

  const all = [validate, reopen, addHeader, complete, keepAsIs, archive, unarchive, undispatch];

  return {
    busy: () => dispatching.busy() || all.some((a) => a.busy()),
    validate: validate.run,
    reopen: reopen.run,
    addHeader: addHeader.run,
    keepAsIs: keepAsIs.run,
    unarchive: unarchive.run,
    dispatch: (spec: Spec) => dispatching.dispatch([spec]),
    /** Takes out a link to a task that is gone; there is nothing to cancel, so nothing to ask. */
    clearLink: undispatch.run,

    async archive(spec: Spec) {
      const under = below(specs.tree, spec);
      const ok = !under.length || await dialog.confirm({
        title: tn(under.length, 'Archive this spec and {0} sub-spec?', 'Archive this spec and {0} sub-specs?'),
        message: quoted(under.map(nameOf)),
        confirmLabel: t('Archive'),
      });
      if (ok) await archive.run(spec);
    },

    async undispatch(spec: Spec, unfinished: boolean) {
      const ok = await dialog.confirm({
        title: t('Undispatch “{0}”?', nameOf(spec)),
        message: unfinished ? t('This cancels its task and stops the agent.') : t('This removes the link to its task.'),
        confirmLabel: unfinished ? t('Cancel task') : t('Undispatch'),
        cancelLabel: t('Keep task'),
        danger: unfinished,
      });
      if (ok) await undispatch.run(spec);
    },

    async markComplete(spec: Spec) {
      const ok = await dialog.confirm({
        title: t('Complete “{0}”?', nameOf(spec)),
        message: t('The work will not be checked against the spec.'),
        confirmLabel: t('Complete', { as: 'do it' }),
      });
      if (ok) await complete.run(spec);
    },

    async breakDown(spec: Spec) {
      const ok = await dialog.confirm({
        title: t('Break down “{0}”?', nameOf(spec)),
        message: t('An agent splits it into smaller specs, in the chat.'),
        confirmLabel: t('Break down'),
      });
      if (ok) chat.say('/break-down');
    },
  };
}
export type SpecActions = ReturnType<typeof useSpecActions>;
