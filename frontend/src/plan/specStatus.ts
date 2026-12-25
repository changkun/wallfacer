// The word and the colour of a spec's status. The colours rank: what an agent
// can work on, what needs a look, what is done, what no longer holds.
import type { SpecEffort } from '../api/types.gen';
import type { SpecStatus } from '../api/types';
import type { Tone } from '../lib/labels';
import type { Spec } from '../stores/specs';

export const SPEC_STATUS: Record<SpecStatus, { label: string; tone: Tone }> = {
  vague: { label: 'Vague', tone: 'neutral' },
  drafted: { label: 'Drafted', tone: 'neutral' },
  validated: { label: 'Validated', tone: 'run' },
  testing: { label: 'Testing', tone: 'warn' },
  complete: { label: 'Complete', tone: 'ok' },
  stale: { label: 'Stale', tone: 'err' },
  archived: { label: 'Archived', tone: 'neutral' },
};

export const EFFORT: Record<SpecEffort, string> = { small: 'Small', medium: 'Medium', large: 'Large', xlarge: 'Extra large' };

/** A file without a spec header has no status; it is a document among the specs. */
export function statusOf(spec: Spec): { label: string; tone: Tone } {
  return spec.spec.doc ? { label: 'Document', tone: 'neutral' } : SPEC_STATUS[spec.spec.status] ?? { label: 'Unknown', tone: 'neutral' };
}

/** What to call a spec that may have no title. */
export const nameOf = (spec: Spec): string => spec.spec.title || spec.path;

export function specStatusPill(status: string | undefined): string {
  return `pill-${SPEC_STATUS[status as SpecStatus]?.tone ?? 'neutral'}`;
}
