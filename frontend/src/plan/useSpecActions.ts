// What a person can do with the spec that is open. The server decides whether
// it is allowed, writes the file and commits it.
import { api } from '../api/client';
import type { SpecTransitionResult, SpecUndispatchResult } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { plural } from '../lib/format';
import { inWorkspace } from '../stores/openWorkspace';
import { useSpecStore, type Spec } from '../stores/specs';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { listed, useDispatch } from './dispatch';
import { nameOf } from './specStatus';
import { below } from './tree';

type Verb = 'validate' | 'stale' | 'unstale' | 'dismiss-stale' | 'force-complete' | 'migrate' | 'archive' | 'unarchive';

/** Changes one spec, and shows the change without waiting for the stream. */
export async function transition(verb: Verb, spec: Pick<Spec, 'path' | 'workspace'>): Promise<SpecTransitionResult> {
  const result = await api<SpecTransitionResult>('POST', inWorkspace('/specs/transition'), { action: verb, workspace: spec.workspace, path: spec.path });
  await useSpecStore().fetchTree();
  return result;
}

export function useSpecActions() {
  const specs = useSpecStore();
  const dialog = useDialogStore();
  const chat = useChatWindowStore();
  const dispatching = useDispatch();

  const simple = (verb: Verb, failed: string, done?: string) => useAction((spec: Spec) => transition(verb, spec), { failed, done });
  const validate = simple('validate', 'The spec was not validated.');
  const reopen = simple('unstale', 'The spec was not reopened.');
  const addHeader = simple('migrate', 'The spec header was not added.', 'The file has a spec header now, as a draft.');
  const complete = simple('force-complete', 'The spec was not marked as complete.');

  const answerStale = (verb: 'stale' | 'dismiss-stale', failed: string) => useAction(async (spec: Spec) => {
    await transition(verb, spec);
    await specs.findStale();
  }, { failed });
  const markStale = answerStale('stale', 'The spec was not marked as stale.');
  const keepAsIs = answerStale('dismiss-stale', 'The note was not dismissed.');

  const archive = useAction((spec: Spec) => transition('archive', spec), {
    failed: 'The spec was not archived.',
    done: (_result, spec) => `“${nameOf(spec)}” was archived.`,
    undo: (_result, spec) => transition('unarchive', spec),
  });
  const unarchive = useAction((spec: Spec) => transition('unarchive', spec), {
    failed: 'The spec was not unarchived.',
    done: (_result, spec) => `“${nameOf(spec)}” is a draft again.`,
    undo: (_result, spec) => transition('archive', spec),
  });

  const undispatch = useAction(async (spec: Spec) => {
    await api<SpecUndispatchResult>('POST', inWorkspace('/specs/transition'), { action: 'undispatch', workspace: spec.workspace, paths: [spec.path] });
    await specs.fetchTree();
  }, { failed: 'The spec was not taken back from the board.' });

  const all = [validate, reopen, addHeader, complete, markStale, keepAsIs, archive, unarchive, undispatch];

  return {
    busy: () => dispatching.busy() || all.some((a) => a.busy()),
    validate: validate.run,
    reopen: reopen.run,
    addHeader: addHeader.run,
    markStale: markStale.run,
    keepAsIs: keepAsIs.run,
    unarchive: unarchive.run,
    dispatch: (spec: Spec) => dispatching.dispatch([spec]),
    /** Takes out a link to a task that is gone; there is nothing to cancel, so nothing to ask. */
    clearLink: undispatch.run,

    async archive(spec: Spec) {
      const under = below(specs.tree, spec);
      const ok = !under.length || await dialog.confirm({
        title: `Archive this spec and the ${under.length === 1 ? 'spec' : plural(under.length, 'spec')} under it?`,
        message: `${listed(under.map(nameOf))} ${under.length === 1 ? 'is' : 'are'} archived with it. Archived specs are kept, but left out of the list and of the checks.`,
        confirmLabel: 'Archive',
      });
      if (ok) await archive.run(spec);
    },

    async undispatch(spec: Spec, unfinished: boolean) {
      const ok = await dialog.confirm({
        title: `Undispatch “${nameOf(spec)}”?`,
        message: unfinished ? 'Its task is cancelled, and an agent that works on it is stopped. The spec stays validated.' : 'The spec is no longer linked to its task, and stays validated.',
        confirmLabel: unfinished ? 'Cancel the task' : 'Undispatch',
        cancelLabel: 'Keep it',
        danger: unfinished,
      });
      if (ok) await undispatch.run(spec);
    },

    async markComplete(spec: Spec) {
      const ok = await dialog.confirm({
        title: `Mark “${nameOf(spec)}” as complete?`,
        message: 'The work is then not compared with the spec.',
        confirmLabel: 'Mark as complete',
      });
      if (ok) await complete.run(spec);
    },

    async breakDown(spec: Spec) {
      const ok = await dialog.confirm({
        title: `Break down “${nameOf(spec)}”?`,
        message: 'An agent splits it into smaller specs. You can follow it in the chat.',
        confirmLabel: 'Break down',
      });
      if (ok) chat.say('/break-down');
    },
  };
}
export type SpecActions = ReturnType<typeof useSpecActions>;
