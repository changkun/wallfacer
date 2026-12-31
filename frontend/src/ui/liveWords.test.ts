import { describe, expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import LiveWords from './LiveWords.vue';

describe('the words for what goes on', () => {
  const partsOf = async (text: string, end?: string) => {
    const { host } = await show(LiveWords, { pinia: stores(), props: { text, end } });
    return [host.textContent, ...[...host.querySelectorAll('.live-words > span')].map((el) => el.textContent)];
  };

  it('are one text, whose end stays where there is no room for all of it', async () => {
    expect(await partsOf('Reading internal/week.go', '/week.go')).toEqual(['Reading internal/week.go', 'Reading internal', '/week.go']);
    expect(await partsOf('Thinking')).toEqual(['Thinking', 'Thinking']);
    expect(await partsOf('Reading week.go', '/other.go')).toEqual(['Reading week.go', 'Reading week.go']);
  });
});
