import { describe, expect, it } from 'vitest';
import { specStatusPill } from './specStatus';

describe('the colour of a status', () => {
  it.each([['validated', 'pill-run'], ['testing', 'pill-warn'], ['complete', 'pill-ok'], ['stale', 'pill-err'], ['archived', 'pill-neutral'], ['from tomorrow', 'pill-neutral'], [undefined, 'pill-neutral']])('%s is %s', (status, pill) => {
    expect(specStatusPill(status)).toBe(pill);
  });
});
