// What only the person settles before the work goes on, beside what was checked: a merge that was
// stopped, an agent that has had its turns, and a question. They come first among what is open.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import { useTaskActions } from '../actions';
import { questionOf } from '../notes';
import type { Check } from './checks';
import MergeStop from './MergeStop.vue';
import { askedIn } from './question';

const more = markRaw(MergeStop);

export function useToSettle(task: () => TaskRecord) {
  const actions = useTaskActions();

  function stopped(): Check[] {
    const { status, landing, held_hooks: held } = task();
    const stop = status === 'waiting' && landing?.stop;
    if (!stop) return [];
    return [{
      key: 'merge', name: '', text: stop.text, standing: 'failed', word: '',
      below: stop.detail || stop.uncommitted ? { is: more, props: { task: task(), stop } } : undefined,
      // The hooks that a person allows first are the main step of the task.
      step: held ? undefined : { id: 'done', ...actions.acceptAgain(task()) },
    }];
  }

  function paused(): Check[] {
    const name = actions.pauseOf(task());
    return name ? [{ key: 'pause', name, standing: 'unclear', word: '', step: { id: 'resume', ...actions.named(task(), 'resume') } }] : [];
  }

  function asked(): Check[] {
    const name = questionOf(task());
    return name ? [{ key: 'question', name, text: askedIn(task().result)?.question, standing: 'unclear', word: '', asks: true }] : [];
  }

  return computed(() => [...stopped(), ...paused(), ...asked()]);
}
