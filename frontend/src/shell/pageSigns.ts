// What the entry of a page in the navigation says besides its name: how many things there wait
// for the person, or with a dot alone that something is new. It is the same in the sidebar, in
// the bar at the foot of a phone and in the title of the browser tab. What runs is not counted.
import { computed } from 'vue';
import { useWaitingErrors } from '../production/waiting';
import { useWorkNow } from '../task/now';
import { useNewTasks } from './useNewTasks';

export interface PageSign {
  /** In words, for a tooltip and a screen reader. */
  text: string;
  /** How many wait. Without it there is a dot. */
  count?: number;
  /** Of the dot: something is wrong, or something waits that has no number. */
  tone?: 'wrong' | 'waits';
}

/** Each kind of what waits, with its number and its word. */
function waits(...kinds: [count: number, word: string][]): PageSign | undefined {
  const count = kinds.reduce((sum, [n]) => sum + n, 0);
  return count ? { count, text: kinds.filter(([n]) => n).map(([n, word]) => `${n} ${word}`).join(', ') } : undefined;
}

/** By the ID of the page. */
export function usePageSigns() {
  const { needs } = useWorkNow();
  const hasNewTasks = useNewTasks();
  const errors = useWaitingErrors();
  return computed<Partial<Record<string, PageSign>>>(() => {
    const failed = needs.value.filter((t) => t.status === 'failed').length;
    return {
      board: waits([needs.value.length - failed, 'waiting'], [failed, 'failed']) ?? (hasNewTasks.value ? { text: 'New tasks' } : undefined),
      shipping: errors.words ? { text: errors.words, tone: 'wrong' } : undefined,
    };
  });
}

/** What a person reads of an entry, where a number or a dot stands beside its name. */
export const spoken = (name: string, sign?: Pick<PageSign, 'text'>) => (sign ? `${name}, ${sign.text}` : undefined);
