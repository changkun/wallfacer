// The schedule from one moment to another, which follows what happens to it.
import { api } from '../api/client';
import type { Schedule } from '../api/types';
import { withOffset } from '../lib/days';
import { useSse } from '../lib/useSse';
import { useResource } from '../ui/resource';

export function useSchedule(range: () => readonly [from: number, to: number]) {
  const schedule = useResource((signal) => {
    const [from, to] = range();
    return api<Schedule>('GET', `/api/schedule?${new URLSearchParams({ from: withOffset(from), to: withOffset(to) })}`, undefined, signal);
  }, { reloadOn: [() => range().join()] });
  // What changed before the server began to look is not told, so it is asked then too.
  useSse({ url: '/api/schedule/stream', listeners: { changed: schedule.reload }, onOpen: schedule.reload });
  return schedule;
}
