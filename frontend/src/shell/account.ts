import type { Account } from '../api/types';
import { t } from '../i18n';

export const nameOf = (me: Account): string => me.name || me.email;

/**
 * What a sign-in may do and for whom, in one line: "Platform admin · Personal".
 * The role somebody has in an organization is not known here, so none is named.
 */
export function standing(me: Account): string {
  const admin = me.roles.includes('platform_admin') ? t('Platform admin') : '';
  return [admin, me.org_name || t('Personal')].filter(Boolean).join(' · ');
}
