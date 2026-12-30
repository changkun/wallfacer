// What a connection to calendars is called.
import type { CalendarAccount } from '../api/types';
import { t } from '../i18n';

/** The name that the server gives to the one of macOS. It stays until the person renames it. */
const GIVEN = 'Apple Calendar';

export const calendarName = ({ kind, name }: CalendarAccount) => (kind === 'mac' && name === GIVEN ? t('Apple Calendar') : name);
