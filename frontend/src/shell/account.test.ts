import { describe, expect, it } from 'vitest';
import type { Principal } from 'latere-ui';
import { nameOf, standing } from './account';

const me: Principal = { principal_id: 'u1', email: 'ada@example.com', org_id: '', orgs: [] };

describe('who is signed in', () => {
  it('has the best name that there is', () => {
    expect(nameOf(me)).toBe('ada@example.com');
    expect(nameOf({ ...me, name: 'ada' })).toBe('ada');
    expect(nameOf({ ...me, name: 'ada', display_name: 'Ada Lovelace' })).toBe('Ada Lovelace');
  });

  it('acts for an organization or for themselves', () => {
    expect(standing(me)).toBe('Personal');
    expect(standing({ ...me, org_id: 'o1', org_name: 'Design Studio' })).toBe('Design Studio');
  });

  it('is an admin of the platform only by that role', () => {
    expect(standing({ ...me, roles: ['platform_admin'] })).toBe('Platform admin · Personal');
    expect(standing({ ...me, roles: ['member'] })).toBe('Personal');
    // A flag that older sign-ins carry gives no role.
    expect(standing({ ...me, is_superadmin: true } as Principal)).toBe('Personal');
  });
});
