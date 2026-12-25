import type { Principal } from 'latere-ui';

// The server sends the roles that a sign-in carries; the shared type lacks them.
declare module 'latere-ui' {
  interface Principal {
    roles?: string[];
  }
}

export const nameOf = (me: Principal): string => me.display_name || me.name || me.email;

/**
 * What a sign-in may do and for whom, in one line: "Platform admin · Personal".
 * The role somebody has in an organization is not known here, so none is named.
 */
export function standing(me: Principal): string {
  const admin = me.roles?.includes('platform_admin') ? 'Platform admin' : '';
  return [admin, me.org_name || 'Personal'].filter(Boolean).join(' · ');
}
