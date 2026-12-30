// Which parts of the work the map shows. The choice is kept in the browser. What is over is of no
// use for what comes next, so it is hidden at first.
import { t } from '../../i18n';
import { getStored, setStored } from '../../lib/storage';
import type { Part } from './graph';

const KEY = 'wallfacer-map-parts';
export const PARTS: Record<Part, string> = { open: t('Open', { as: 'state' }), waiting: t('Waiting'), done: t('Done') };
const isPart = (word: string): word is Part => word in PARTS;

export const shownParts = (): ReadonlySet<Part> => new Set((getStored(KEY) ?? 'open,waiting').split(',').filter(isPart));
export const keepParts = (parts: ReadonlySet<Part>) => { setStored(KEY, [...parts].join()); };
