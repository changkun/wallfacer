import { describe, expect, it } from 'vitest';
import { aChat } from '../../tests/chat';
import { byAge, chatOfTask, isUnnamed, titleFrom } from './chatList';

const now = new Date(2026, 5, 15, 9).getTime();
const at = (id: string, day: number, hour = 12) => aChat(id, id, { updated: new Date(2026, 5, day, hour).toISOString() });

describe('the list of the chats', () => {
  it('is grouped by the day of the last message, the newest first', () => {
    const groups = byAge([at('early', 15, 1), at('late', 15, 8), at('evening', 14, 23), at('month', 1), at('may', -20)], now);
    expect(groups.map((g) => [g.label, g.chats.map((c) => c.id)])).toEqual([
      ['Today', ['late', 'early']], ['Previous 7 days', ['evening']], ['Previous 30 days', ['month']], ['Older', ['may']],
    ]);
  });

  it('puts a chat with a clock that is ahead under today, and one without a time last', () => {
    const groups = byAge([at('ahead', 16), aChat('none', 'none', { updated: '0001-01-01T00:00:00Z' })], now);
    expect(groups.map((g) => g.label)).toEqual(['Today', 'Older']);
  });

  it('names a chat after its first message', () => {
    expect(titleFrom('  fix\n the   bug ')).toBe('fix the bug');
    const long = titleFrom('x'.repeat(80));
    expect(long).toHaveLength(48);
    expect(long.endsWith('…')).toBe(true);
    expect(isUnnamed(aChat('a', 'Chat 12'))).toBe(true);
    expect(isUnnamed(aChat('a', 'Chat about rails'))).toBe(false);
  });

  it('finds the chat about a task that was used last', () => {
    const task = (id: string, day: number, over = {}) => ({ ...at(id, day), mode: 'task' as const, task_id: 't', ...over });
    expect(chatOfTask([task('old', 1), task('new', 3), task('gone', 5, { archived: true })], 't')?.id).toBe('new');
    expect(chatOfTask([at('a', 1)], 't')).toBeUndefined();
  });
});
