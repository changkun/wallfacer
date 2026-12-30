// The word and the colour of a spec's status. The colours rank: what an agent
// can work on, what needs a look, what is done, what no longer holds.
import type { SpecEffort } from '../api/types.gen';
import type { SpecStatus } from '../api/types';
import { t } from '../i18n';
import type { Glyph, Tone } from '../lib/labels';
import type { Spec } from '../stores/specs';

export interface Standing {
  label: string;
  tone: Tone;
  glyph: Glyph;
  /** How far a spec is on its way from an idea to what is built, from 0 to 1. */
  share?: number;
}

export const SPEC_STATUS: Record<SpecStatus, Standing> = {
  vague: { label: t('Vague'), tone: 'neutral', glyph: 'todo' },
  drafted: { label: t('Drafted'), tone: 'neutral', glyph: 'ready' },
  validated: { label: t('Validated'), tone: 'run', glyph: 'part', share: 0.5 },
  testing: { label: t('Testing', { as: 'spec' }), tone: 'warn', glyph: 'part', share: 0.8 },
  complete: { label: t('Complete'), tone: 'ok', glyph: 'done' },
  stale: { label: t('Outdated'), tone: 'warn', glyph: 'wait' },
  archived: { label: t('Archived'), tone: 'neutral', glyph: 'cancelled' },
};

export const EFFORT: Record<SpecEffort, string> = { small: t('Small'), medium: t('Medium'), large: t('Large'), xlarge: t('Extra large') };

/** A file without a spec header has no status; it is a document among the specs. */
export function statusOf(spec: Spec): Standing {
  return spec.spec.doc ? { label: t('Document'), tone: 'neutral', glyph: 'ready' } : SPEC_STATUS[spec.state] ?? { label: t('Unknown'), tone: 'neutral', glyph: 'todo' };
}

const isOne = ({ spec }: Spec, ...of: SpecStatus[]) => !spec.doc && of.includes(spec.status);
export const canBreakDown = (spec: Spec) => isOne(spec, 'drafted', 'validated');
export const canArchive = (spec: Spec) => isOne(spec, 'vague', 'drafted', 'validated', 'testing', 'complete', 'stale');

/** What to call a spec that may have no title. */
export const nameOf = (spec: Spec): string => spec.spec.title || spec.path;
