// What the entry of a page in the navigation says besides its name: how much there waits for the
// person, or with a dot alone that something is new. It is the same in the sidebar and in the bar
// at the foot of a phone. What runs is not counted.
import { computed } from 'vue';
import { useWaitingErrors } from '../production/waiting';
import { needsOf } from '../shipping/needs';
import { useShippingStore } from '../shipping/state';
import { useWorkNow } from '../task/now';
import { useNewTasks } from './useNewTasks';

export interface PageSign {
  /** In words, for a tooltip and a screen reader. */
  text: string;
  /** How much waits. Without it there is a dot. */
  count?: number;
  /** The dot is gold: it waits as well, and has no number. */
  waits?: boolean;
}

/** Each kind of what waits, with its number and its word. */
function waiting(...kinds: [count: number, word: string][]): PageSign | undefined {
  const count = kinds.reduce((sum, [n]) => sum + n, 0);
  return count ? { count, text: kinds.filter(([n]) => n).map(([n, word]) => `${n} ${word}`).join(', ') } : undefined;
}

/** By the ID of the page. */
export function usePageSigns() {
  const { needs } = useWorkNow();
  const hasNewTasks = useNewTasks();
  const errors = useWaitingErrors();
  const { page } = useShippingStore();
  return computed<Partial<Record<string, PageSign>>>(() => {
    const failed = needs.value.filter((t) => t.status === 'failed').length;
    // The errors come with the stream of the tasks, so that no source is asked for this.
    const toShip = (page.data.value ? needsOf(page.data.value, undefined).count : 0) + errors.count;
    return {
      board: waiting([needs.value.length - failed, 'waiting'], [failed, 'failed']) ?? (hasNewTasks.value ? { text: 'New tasks' } : undefined),
      shipping: waiting([toShip, 'waiting']),
    };
  });
}

/** What a person reads of an entry, where a number or a dot stands beside its name. */
export const spoken = (name: string, sign?: Pick<PageSign, 'text'>) => (sign ? `${name}, ${sign.text}` : undefined);
