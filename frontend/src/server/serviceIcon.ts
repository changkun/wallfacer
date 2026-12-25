import type { IconName } from '../ui/icons';

/** The mark of a sign-in service, for those that have one here. */
export const serviceIcon = (id: string): IconName | undefined => MARKS[id];

const MARKS: Record<string, IconName | undefined> = { google: 'google', github: 'github' };
