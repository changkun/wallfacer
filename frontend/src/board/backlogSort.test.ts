import { describe, expect, it } from 'vitest';
import { sortBacklog } from './backlogSort';

const t = (id: string, ...tags: string[]): { id: string; tags?: string[] } => (tags.length ? { id, tags } : { id });
const order = (list: { id: string }[]) => list.map((x) => x.id).join(' ');

describe('sortBacklog', () => {
  it('leaves the order of the person alone', () => {
    const list = [t('a', 'impact:1'), t('b', 'impact:9')];
    expect(sortBacklog(list, 'manual')).toBe(list);
  });

  it('puts the highest impact first, by the tag that the card shows', () => {
    expect(order(sortBacklog([t('a', 'impact:1'), t('b', 'ui', 'impact:10'), t('c', 'Impact: 5')], 'impact'))).toBe('b c a');
  });

  it('puts tasks without an impact last, in their order', () => {
    expect(order(sortBacklog([t('a'), t('b', 'impact:3'), t('c'), t('d', 'impact:7')], 'impact'))).toBe('d b a c');
  });

  it('keeps the order of equal ones', () => {
    expect(order(sortBacklog([t('a', 'impact:5'), t('b', 'impact:5'), t('c', 'impact:high')], 'impact'))).toBe('a b c');
  });
});
