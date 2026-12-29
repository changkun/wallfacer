// What a test of the work has found, with what its agent wrote about it.
import { computed, markRaw } from 'vue';
import type { TaskEvent, TaskRecord } from '../../api/types';
import { plural } from '../../lib/format';
import { sinceTest } from '../notes';
import type { Check, CheckSource } from './checks';
import { answersOf } from './events';
import TestReport from './TestReport.vue';

const report = markRaw(TestReport);

export function useTestCheck(task: () => TaskRecord, events: () => TaskEvent[]): CheckSource {
  const answers = computed(() => answersOf(events(), task().steps).filter((a) => a.test).reverse());
  const found = computed((): Pick<Check, 'standing' | 'word' | 'note'> | null => {
    const { is_test_run: tests, status, last_test_result: result, test_fail_count: failed = 0 } = task();
    if (tests && status === 'in_progress') return { standing: 'running', word: 'Running' };
    const since = sinceTest(task());
    switch (result) {
      case 'pass': return { standing: 'passed', word: 'Passed', note: since ? `${plural(since, 'commit')} since` : undefined };
      case 'fail': return { standing: 'failed', word: 'Failed', note: failed > 1 ? `${failed} times in a row` : undefined };
      case 'unknown': return { standing: 'unclear', word: 'Inconclusive' };
      default: return answers.value.length ? { standing: 'open', word: 'Before the last change' } : null;
    }
  });
  return {
    checks: computed(() => (found.value ? [{
      key: 'test', name: 'Test', ...found.value, opens: answers.value.length ? { is: report, props: { answers: answers.value } } : undefined,
    }] : [])),
  };
}
