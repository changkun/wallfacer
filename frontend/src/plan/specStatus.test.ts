import { describe, expect, it } from 'vitest';
import type { Spec } from '../stores/specs';
import { statusOf } from './specStatus';

describe('the word for a status', () => {
  it.each([['validated', 'Validated'], ['from tomorrow', 'Unknown'], [undefined, 'Unknown']])('%s is %s', (status, label) => {
    expect(statusOf({ spec: {}, state: status } as Spec).label).toBe(label);
  });
});
