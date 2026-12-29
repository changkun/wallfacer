// What a review of the work has found.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import { plural } from '../../lib/format';
import { plainText } from '../../lib/plainText';
import { call } from '../../stores/call';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import type { Check, CheckSource } from './checks';
import ReviewShown from './ReviewShown.vue';

const shown = markRaw(ReviewShown);

export function useReviewCheck(task: () => TaskRecord): CheckSource {
  // A review runs while the task waits, and nothing about the task says so.
  const debate = keepFresh(useResource(
    (signal) => call('GET /tasks/{id}/review/transcript', { id: task().id, signal }),
    { reloadOn: [() => task().updated_at] },
  ), () => task().status === 'waiting');

  const found = computed((): Pick<Check, 'standing' | 'word' | 'note'> | null => {
    const { review_outcome: outcome, review_unresolved: open = 0, review_reason: why, review_headline: worst } = task();
    if (debate.data.value?.running) return { standing: 'running', word: 'Running' };
    switch (outcome) {
      case 'clean': return { standing: 'passed', word: 'Passed' };
      case 'attacks': return { standing: 'failed', word: plural(open, 'problem'), note: plainText(worst) };
      case 'unfinished': return { standing: 'unclear', word: 'Incomplete', note: why };
      default: return debate.data.value?.forks.length ? { standing: 'open', word: 'Before the last change' } : null;
    }
  });
  return {
    checks: computed(() => (found.value ? [{
      key: 'review', name: 'Review', ...found.value,
      opens: debate.data.value?.forks.length ? { is: shown, props: { review: debate.data.value, cost: task().usage_breakdown?.review?.cost_usd } } : undefined,
    }] : [])),
    of: debate,
    failed: 'The review could not be loaded.',
  };
}
