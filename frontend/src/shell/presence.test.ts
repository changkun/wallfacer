import { describe, it, expect } from 'vitest';
import { settingsWith } from '../../tests/models';
import { OPEN_CHAT } from '../lib/links';
import { derivePresence } from './presence';

const at = (over = {}) => ({ id: 't1', title: 'Greet', prompt: 'Say hello', status: 'in_progress', ...over }) as never;
const nobody = { tasks: [], chats: [], settings: settingsWith() };

describe('derivePresence', () => {
  it('names the task an agent works on, what it does, and where to see it', () => {
    const r = derivePresence({
      ...nobody,
      tasks: [
        at(), at({ id: 't2', title: '', prompt: 'Wave\nto all', sandbox: 'codex' }),
        at({ id: 't3', status: 'committing' }), at({ id: 't4', status: 'waiting' }),
        at({ id: 't5', steps: [{ name: 'Plan', outcome: 'done' }, { name: 'Implementation' }] }),
        at({ id: 't6', hooks: [{ kind: 'review' }] }),
      ],
    });
    expect(r.map((p) => [p.name, p.doing, p.model])).toEqual([
      ['Greet', undefined, 'claude'], ['Wave', undefined, 'openai'], ['Greet', 'Merging', undefined], ['Greet', 'Implementation', 'claude'], ['Greet', 'Reviewing', undefined],
    ]);
    expect(r[1].to).toEqual({ path: '/board', query: { task: 't2' } });
  });

  it('names each chat in which an agent answers', () => {
    expect(derivePresence({ ...nobody, chats: [{ id: 'c1', name: 'Release plan' }, { id: 'c2', name: 'Docs' }] })).toEqual([
      { id: 'c1', name: 'Chat', doing: 'Answering in “Release plan”', to: OPEN_CHAT, kind: 'chat' },
      { id: 'c2', name: 'Chat', doing: 'Answering in “Docs”', to: OPEN_CHAT, kind: 'chat' },
    ]);
  });
});
