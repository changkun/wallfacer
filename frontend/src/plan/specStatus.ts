// The word and the sign of a spec's status.
import type { SpecEffort } from '../api/types.gen';
import type { SpecStatus } from '../api/types';
import { t } from '../i18n';
import type { Glyph } from '../lib/labels';
import type { Spec } from '../stores/specs';

export interface Standing {
  label: string;
  glyph: Glyph;
  /** How far a spec is on its way from an idea to what is built, from 0 to 1. */
  share?: number;
}

export const SPEC_STATUS: Record<SpecStatus, Standing> = {
  vague: { label: t('Vague'), glyph: 'todo' },
  drafted: { label: t('Drafted'), glyph: 'ready' },
  validated: { label: t('Validated'), glyph: 'part', share: 0.5 },
  testing: { label: t('Testing', { as: 'spec' }), glyph: 'part', share: 0.8 },
  complete: { label: t('Complete'), glyph: 'done' },
  stale: { label: t('Outdated'), glyph: 'wait' },
  archived: { label: t('Archived'), glyph: 'cancelled' },
};

export const EFFORT: Record<SpecEffort, string> = { small: t('Small'), medium: t('Medium'), large: t('Large'), xlarge: t('Extra large') };

/** A file without a spec header has no status; it is a document among the specs. */
export function statusOf(spec: Spec): Standing {
  return spec.spec.doc ? { label: t('Document'), glyph: 'ready' } : SPEC_STATUS[spec.state] ?? { label: t('Unknown'), glyph: 'todo' };
}

const isOne = ({ spec }: Spec, ...of: SpecStatus[]) => !spec.doc && of.includes(spec.status);
export const canBreakDown = (spec: Spec) => isOne(spec, 'drafted', 'validated');
export const canArchive = (spec: Spec) => isOne(spec, 'vague', 'drafted', 'validated', 'testing', 'complete', 'stale');

/** What to call a spec that may have no title. */
export const nameOf = (spec: Spec): string => spec.spec.title || spec.path;
