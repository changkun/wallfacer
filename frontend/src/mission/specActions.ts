// What can be done with a spec from the graph. The server says which of these
// a spec allows; this names them, asks what has to be asked, and sends them.
import { useRouter } from 'vue-router';
import { api, ApiError } from '../api/client';
import type { GraphNode, SpecDispatchResult, SpecNode, SpecRefusal, SpecTree, SpecUndispatchResult } from '../api/types';
import { plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';

export type SpecAction = 'validate' | 'dispatch' | 'undispatch' | 'force-complete' | 'unstale' | 'unarchive';

export const SPEC_ACTIONS: Record<SpecAction, { label: string; title: string }> = {
  dispatch: { label: 'Dispatch', title: 'Make a task of it on the board' },
  validate: { label: 'Validate', title: 'Mark it as ready to be built' },
  undispatch: { label: 'Undispatch', title: 'Cancel its task' },
  'force-complete': { label: 'Mark as complete', title: 'Close it, whatever its tests say' },
  unstale: { label: 'Reopen as draft', title: 'Work on it again' },
  unarchive: { label: 'Unarchive', title: 'Bring it back among the specs' },
};

export const specActionsOf = (node: GraphNode) =>
  (Object.keys(SPEC_ACTIONS) as SpecAction[]).filter((a) => node.available_actions?.includes(a));

/** The spec with that path, and the folder it is in, which the graph does not name. */
export async function findSpec(path: string, signal?: AbortSignal): Promise<{ spec: SpecNode; title: (path: string) => string }> {
  const nodes = (await api<SpecTree>('GET', '/api/specs/tree', undefined, signal)).nodes ?? [];
  const spec = nodes.find((n) => n.path === path);
  if (!spec) throw new Error('The spec is not there any more.');
  return { spec, title: (of) => nodes.find((n) => n.path === of)?.spec?.title || of };
}

/** The reasons for each spec, in place of the general sentence. */
const said = (refused: SpecRefusal[]) => [...new Set(refused.map((r) => r.message))].join(' ');
function explained(e: unknown): unknown {
  const refused = e instanceof ApiError ? e.details.errors as SpecRefusal[] | undefined : undefined;
  return refused?.length ? new Error(said(refused)) : e;
}

export function useSpecActions(changed: () => unknown) {
  const router = useRouter();
  const dialog = useDialogStore();
  const toasts = useToastStore();

  async function agreed(node: GraphNode, what: SpecAction, spec: SpecNode, title: (path: string) => string): Promise<boolean> {
    if (what === 'undispatch') {
      return dialog.confirm({
        title: 'Cancel its task?',
        message: `The task of “${node.label}” is cancelled, and the changes that its agent made are thrown away. The spec stays validated.`,
        confirmLabel: 'Cancel task', cancelLabel: 'Keep', danger: true,
      });
    }
    if (what !== 'dispatch' || !spec.blocked_by?.length) return true;
    return dialog.confirm({
      title: 'Dispatch before its turn?',
      message: `“${node.label}” builds on specs that are not done and have no task: ${spec.blocked_by.map((p) => `“${title(p)}”`).join(', ')}. Its task will not wait for them.`,
      confirmLabel: 'Dispatch anyway',
    });
  }

  const sending = useAction(async (node: GraphNode, what: SpecAction) => {
    const { spec, title } = await findSpec(node.ref);
    if (!await agreed(node, what, spec, title)) return;
    const several = what === 'dispatch' || what === 'undispatch';
    let answer: Partial<SpecDispatchResult & SpecUndispatchResult>;
    try {
      answer = await api('POST', '/api/specs/transition', {
        action: what, workspace: spec.workspace, ...(several ? { paths: [node.ref] } : { path: node.ref }),
      });
    } catch (e) {
      throw explained(e);
    }
    if (answer.errors?.length) toasts.push(said(answer.errors), { kind: 'error' });
    const made = answer.dispatched ?? [];
    if (made.length) {
      toasts.pushWithAction(`${plural(made.length, 'task')} added to the board.`, 'Show', () => {
        void router.push(made.length === 1 ? taskLink(made[0].task_id) : '/board');
      }, { kind: 'success' });
    }
  }, { failed: 'The spec was not changed.' });

  return {
    busy: () => sending.busy(),
    async run(node: GraphNode, what: SpecAction) {
      await sending.run(node, what);
      // A refusal means that what is shown is old.
      await changed();
    },
  };
}
