// What a person can do with a task on the board of their team. A task that is on this computer
// has its own actions beside these.
import type { BoardTask, SharedBoardView } from '../api/types';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { isOver, nameOf, titleOf, type TeamBoard } from './board';
import { hasLeft, holdersOf, may } from './rights';

export type TeamStep = 'take' | 'decline' | 'ask' | 'call-off' | 'edit' | 'give-back' | 'take-away' | 'withdraw';

export const TEAM_STEPS: Record<TeamStep, { label: string; title: string; danger?: boolean }> = {
  take: { label: 'Take', title: 'It is yours then, and your agent can work on it' },
  decline: { label: 'Decline', title: 'It stays there for somebody else' },
  ask: { label: 'Ask somebody…', title: 'Leave it to somebody, if they want it' },
  'call-off': { label: 'Stop asking', title: 'It stays there for whoever wants it' },
  edit: { label: 'Edit', title: 'Change what is to be done' },
  'give-back': { label: 'Give back', title: 'Leave it to whoever wants it' },
  'take-away': { label: 'Take over', title: 'Take it from whoever has it' },
  withdraw: { label: 'Withdraw', title: 'Take it off the board', danger: true },
};

/** Those that the server allows, in the order in which they are offered. */
export function stepsOf(view: SharedBoardView, task: BoardTask): TeamStep[] {
  const { you, people } = view;
  const held = holdersOf(view, task);
  const planned = task.status === 'backlog';
  const free = !task.owner;
  const mine = may(view, 'work', held);
  const answers = may(view, 'answer', held);
  const asked = task.asked === you;
  const allowed: Record<TeamStep, boolean> = {
    take: free && !isOver(task),
    decline: answers && asked,
    ask: free && planned && people.some((p) => p.sees && p.id !== you),
    'call-off': answers && !!task.asked && !asked,
    edit: planned || mine,
    'give-back': mine && !isOver(task) && task.carried !== 'elsewhere',
    'take-away': !free && !mine && !isOver(task) && (may(view, 'take', held) || hasLeft(view, task.owner)),
    withdraw: planned && (free || mine) && !task.carried && may(view, 'withdraw', held),
  };
  return (Object.keys(allowed) as TeamStep[]).filter((step) => allowed[step]);
}

/** Those that go to the server at once. For the other one there is a form. */
export type SentStep = Exclude<TeamStep, 'edit'>;

export function useTeamSteps(board: () => TeamBoard) {
  const dialog = useDialogStore();

  /** Whether the person is sure, where others lose something by it. */
  async function agreed(task: BoardTask, step: SentStep): Promise<boolean> {
    const { view } = board();
    if (step === 'take-away') {
      const [name, theirs] = [titleOf(view, task.owner), nameOf(view, task.owner)];
      return dialog.confirm({
        title: `Take it from ${theirs}?`,
        message: `“${task.title}” is yours then. When an agent of ${theirs} works on it, that stops. ${name} keeps what it has done so far, and you begin anew.`,
        confirmLabel: 'Take over', danger: true,
      });
    }
    return step !== 'withdraw' || dialog.confirm({
      title: 'Withdraw this task?', message: `“${task.title}” goes from the board for everybody, with all that was said about it.`,
      confirmLabel: 'Withdraw', cancelLabel: 'Keep', danger: true,
    });
  }

  const doing = useAction((task: BoardTask, step: SentStep, to?: string) => {
    const at = `/tasks/${task.id}`;
    const own = (change: object) => board().ask('POST', `${at}/owner`, change);
    switch (step) {
      case 'take': return own({ do: 'take' });
      case 'take-away': return own({ do: 'take', from: task.owner });
      case 'decline':
      case 'call-off': return own({ do: 'decline' });
      case 'give-back': return own({ do: 'give_back', to });
      case 'ask': return own({ do: 'ask', to });
      case 'withdraw': return board().ask('DELETE', at);
    }
  }, { failed: 'Nothing was changed.', key: (task) => task.id });

  /** Answers whether it was done. */
  const run = async (task: BoardTask, step: SentStep, to?: string) => await agreed(task, step) && doing.run(task, step, to);
  return { run, busy: (task: Pick<BoardTask, 'id'>) => doing.busy(task.id) };
}
