// What only the person settles before the work goes on, beside what was checked: a merge that was
// stopped, and an agent that has had its turns. They come first among what is open.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookRun } from '../../api/types.gen';
import { fromServer } from '../../i18n';
import { asksToLook } from '../../landing/line';
import { useTaskActions } from '../actions';
import { isOutdated } from '../notes';
import type { Check } from './checks';
import MergeStop from './MergeStop.vue';

const more = markRaw(MergeStop);

/** The hook before the merge that has stopped it. It has no line beside that of the merge, but for a review, which has one for each problem. */
export function stoppedBy(task: TaskRecord): HookRun | undefined {
  if (task.status !== 'waiting' || task.landing?.stop?.problem !== 'check') return undefined;
  return task.hooks?.find((r) => r.moment === 'landing' && r.kind !== 'review' && (r.outcome === 'failed' || r.outcome === 'impossible') && !isOutdated(task, r));
}

export function useToSettle(task: () => TaskRecord) {
  const actions = useTaskActions();

  function stopped(): Check[] {
    const { status, landing, held_hooks: held } = task();
    const stop = status === 'waiting' && landing?.stop;
    if (!stop) return [];
    const by = stoppedBy(task());
    return [{
      key: 'merge', name: '', text: fromServer(stop.text), standing: asksToLook(stop) ? 'unclear' : 'failed', word: '',
      below: stop.detail || stop.uncommitted ? { is: more, props: { task: task(), stop, by } } : undefined,
      fix: by?.outcome === 'failed' ? stop.text : undefined,
      // The hooks that a person allows first are the main step of the task, and to commit their own changes comes before to merge.
      step: held ? undefined : { id: 'done', ...actions.acceptAgain(task(), stop), ...(stop.uncommitted && { merges: false }) },
    }];
  }

  function paused(): Check[] {
    const name = actions.pauseOf(task());
    return name ? [{ key: 'pause', name, standing: 'unclear', word: '', step: { id: 'resume', ...actions.named(task(), 'resume') } }] : [];
  }

  return computed(() => [...stopped(), ...paused()]);
}
