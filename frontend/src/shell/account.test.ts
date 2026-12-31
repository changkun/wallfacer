import { expect, it } from 'vitest';
import type { Account } from '../api/types';
import { nameOf } from './account';

const me: Account = { sub: 'u1', email: 'ada@example.com', name: '', avatar_url: '', initials: 'A' };

it('has the best name that there is', () => {
  expect(nameOf(me)).toBe('ada@example.com');
  expect(nameOf({ ...me, name: 'Ada Lovelace' })).toBe('Ada Lovelace');
});
