import { describe, expect, it } from 'vitest';
import type { Spec } from '../stores/specs';
import { statusOf } from './specStatus';

describe('the colour of a status', () => {
  it.each([['validated', 'run'], ['testing', 'warn'], ['complete', 'ok'], ['stale', 'warn'], ['archived', 'neutral'], ['from tomorrow', 'neutral'], [undefined, 'neutral']])('%s is %s', (status, tone) => {
    expect(statusOf({ spec: {}, state: status } as Spec).tone).toBe(tone);
  });
});
