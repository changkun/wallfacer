// The history of the demo. The window belongs to the page around it, whose own history must not
// change, so the steps are kept here. Unlike `createMemoryHistory` it knows of each step what was
// before and after it, as a browser does, which the arrows of the console ask for.
import type { HistoryState, RouterHistory } from 'vue-router';

type Listener = Parameters<RouterHistory['listen']>[0];
type Told = Parameters<Listener>[2];
interface Step { at: string; state: HistoryState }

export function historyFrom(first: string): RouterHistory {
  let steps: Step[] = [{ at: first, state: { back: null, current: first, forward: null, position: 0 } }];
  let now = 0;
  let listeners: Listener[] = [];
  return {
    base: '#',
    get location() { return steps[now].at; },
    get state() { return steps[now].state; },
    createHref: (to) => `#${to}`,
    push(to, data) {
      const { at, state } = steps[now];
      state.forward = to;
      now += 1;
      steps = [...steps.slice(0, now), { at: to, state: { back: at, current: to, forward: null, position: now, ...data } }];
    },
    replace(to, data) {
      steps[now] = { at: to, state: { ...steps[now].state, ...data, current: to } };
    },
    go(delta, told = true) {
      const [from, was] = [steps[now].at, now];
      now = Math.min(Math.max(now + delta, 0), steps.length - 1);
      if (!told || now === was) return;
      const step = { type: 'pop', direction: now < was ? 'back' : 'forward', delta: now - was } as Told;
      for (const listener of listeners) listener(steps[now].at, from, step);
    },
    listen(listener) {
      listeners = [...listeners, listener];
      return () => { listeners = listeners.filter((l) => l !== listener); };
    },
    destroy() { listeners = []; },
  };
}
