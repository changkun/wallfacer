// What a person can do with a task on the board of their team. A task that is on this computer
// has its own actions beside these.
import type { BoardTask, SharedBoardView } from '../api/types';
import { isOver } from '../lib/taskStatus';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { nameOf, titleOf, type TeamBoard } from './board';
import { hasLeft, holdersOf, may } from './rights';

export type TeamStep = 'take' | 'decline' | 'ask' | 'call-off' | 'edit' | 'give-back' | 'take-away' | 'withdraw';

export const TEAM_STEPS: Record<TeamStep, { label: string; title: string; danger?: boolean }> = {
  take: { label: 'Take', title: 'Assign it to yourself' },
  decline: { label: 'Decline', title: 'Leave it unassigned' },
  ask: { label: 'Ask someone…', title: 'Ask a member to take it' },
  'call-off': { label: 'Stop asking', title: 'Leave it unassigned' },
  edit: { label: 'Edit', title: 'Edit the description and settings' },
  'give-back': { label: 'Give back', title: 'Unassign it, or assign it to a teammate' },
  'take-away': { label: 'Take over', title: 'Assign it to yourself' },
  withdraw: { label: 'Delete', title: 'Delete it for everyone', danger: true },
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
        title: `Take over from ${theirs}?`,
        message: `“${task.title}” is assigned to you, and you start from the beginning. The agent of ${theirs} stops. ${name} keeps the work so far.`,
        confirmLabel: 'Take over', danger: true,
      });
    }
    return step !== 'withdraw' || dialog.confirm({
      title: 'Delete this task?', message: `“${task.title}” and its messages are deleted for everyone.`,
      confirmLabel: 'Delete task', cancelLabel: 'Keep task', danger: true,
    });
  }

  const doing = useAction((task: BoardTask, step: SentStep, to?: string) => {
    const { ask } = board();
    switch (step) {
      case 'take': return ask.handOn(task.id, { do: 'take' });
      case 'take-away': return ask.handOn(task.id, { do: 'take', from: task.owner });
      case 'decline':
      case 'call-off': return ask.handOn(task.id, { do: 'decline' });
      case 'give-back': return ask.handOn(task.id, { do: 'give_back', to });
      case 'ask': return ask.handOn(task.id, { do: 'ask', to });
      case 'withdraw': return ask.withdraw(task.id);
    }
  }, { failed: 'The task was not changed.', key: (task) => task.id });

  /** Answers whether it was done. */
  const run = async (task: BoardTask, step: SentStep, to?: string) => await agreed(task, step) && doing.run(task, step, to);
  return { run, busy: (task: Pick<BoardTask, 'id'>) => doing.busy(task.id) };
}
