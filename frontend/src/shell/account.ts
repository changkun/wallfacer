import type { Account } from '../api/types';

export const nameOf = (me: Account): string => me.name || me.email;
