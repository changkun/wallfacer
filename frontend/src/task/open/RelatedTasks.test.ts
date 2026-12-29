import { expect, it } from 'vitest';
import { show, stores } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { useTaskStore } from '../../stores/tasks';
import type { Dependency } from '../dependencies';
import RelatedTasks from './RelatedTasks.vue';

it('has the mark of the state of each task, and of what became of its work', async () => {
  const pinia = stores();
  useTaskStore().replace([
    aTask({ id: 'works', status: 'in_progress' }), aTask({ id: 'broke', status: 'failed' }),
    aTask({ id: 'again', status: 'in_progress' }), aTask({ id: 'off', status: 'cancelled' }),
  ]);
  const tasks: Dependency[] = [
    { id: 'works', name: 'works', state: 'open' }, { id: 'broke', name: 'broke', state: 'open' }, { id: 'again', name: 'landed, and works again', state: 'done' },
    { id: 'off', name: 'off', state: 'never' }, { id: 'gone', name: 'gone', state: 'never' }, { id: 'theirs', name: 'theirs', state: 'open', team: true }, { id: 'new', name: 'new', state: 'unknown' },
  ];
  const { host } = await show(RelatedTasks, { pinia, props: { title: 'Blocked by', tasks } });
  expect([...host.querySelectorAll('li [role="img"]')].map((g) => g.getAttribute('aria-label')))
    .toEqual(['In progress', 'Failed', 'Done', 'Cancelled', 'Deleted', 'Not done', 'Unknown']);
});
