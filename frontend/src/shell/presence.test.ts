import { describe, it, expect } from 'vitest';
import { derivePresence } from './presence';

describe('derivePresence', () => {
  it('names an agent by the task it works on', () => {
    const r = derivePresence([{ id: 'b4e13ac4-xxxx', title: 'Greet', prompt: 'Say hello' }, { id: 'deadbeef-yyyy', prompt: 'Wave\nto all' }], null);
    expect(r).toEqual([
      { id: 'b4e13ac4-xxxx', label: 'Greet', kind: 'agent' },
      { id: 'deadbeef-yyyy', label: 'Wave', kind: 'agent' },
    ]);
  });

  it('appends self with name preference, then email, then "you"', () => {
    expect(derivePresence([], { name: 'Changkun', email: 'c@x' }).at(-1)).toEqual({ id: 'self', label: 'Changkun', kind: 'self' });
    expect(derivePresence([], { email: 'c@x' }).at(-1)).toMatchObject({ label: 'c@x', kind: 'self' });
    expect(derivePresence([], {}).at(-1)).toMatchObject({ label: 'you' });
  });

  it('no self entry when not signed in', () => {
    expect(derivePresence([{ id: 'a-1', prompt: 'x' }], null)).toHaveLength(1);
  });

  it('empty when no agents and no user', () => {
    expect(derivePresence([], null)).toEqual([]);
  });
});
