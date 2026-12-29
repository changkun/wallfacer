// How much waits for the person on the pages Board and Shipping, as the rail and the bar at
// the foot of a phone show it.
import { computed } from 'vue';
import { useWaitingErrors } from '../production/waiting';
import { needsOf } from '../shipping/needs';
import { useShippingStore } from '../shipping/state';
import { useTaskStore } from '../stores/tasks';

export interface Waits { count: number; text: string }

export function useWaits() {
  const tasks = useTaskStore();
  const errors = useWaitingErrors();
  const { page } = useShippingStore();
  const of = (waiting: number, failed = 0): Waits | undefined => (waiting + failed
    ? { count: waiting + failed, text: [waiting && `${waiting} waiting`, failed && `${failed} failed`].filter(Boolean).join(', ') } : undefined);
  return computed<Record<string, Waits | undefined>>(() => ({
    board: of(tasks.counts.waiting, tasks.counts.failed),
    // The errors come with the stream of the tasks, so that no source is asked for this.
    shipping: of((page.data.value ? needsOf(page.data.value, undefined).count : 0) + errors.count),
  }));
}
