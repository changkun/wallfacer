import { describe, expect, it } from 'vitest';
import { ACTIVITY, FAILURE, HARNESS, TASK_STATUS, labelOf } from './labels';

describe('labels', () => {
  it('are words, not values', () => {
    const words = [...Object.values(TASK_STATUS).map((s) => s.label), ...Object.values(FAILURE), ...Object.values(HARNESS), ...Object.values(ACTIVITY)];
    for (const w of words) expect(w).toMatch(/^[A-Z][^_]*$/);
  });
  it('hide a value this page does not know', () => {
    expect([labelOf(ACTIVITY, 'review'), labelOf(ACTIVITY, 'new_thing'), labelOf(ACTIVITY, undefined)]).toEqual(['Review', 'Other', '']);
  });
});
