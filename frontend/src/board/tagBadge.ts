// How a tag of a task is read. priority:* and impact:* are structured; spawned-by:* holds the
// ID of the routine that made the task, which says nothing to a reader; everything else is a
// label.

export type TagKind = 'priority' | 'impact' | 'spawned' | 'label';

// The priority levels that earn a color. Everything else is ink.
export type TagTone = 'warn' | 'err' | '';

export interface RenderedTag {
  rawTag: string;
  kind: TagKind;
  label: string;
  tone: TagTone;
}

export function classifyTag(rawTag: string): RenderedTag {
  const lower = rawTag.toLowerCase();
  if (lower.startsWith('priority:')) {
    const level = rawTag.slice('priority:'.length).trim() || 'priority';
    const l = level.toLowerCase();
    const tone: TagTone = l === 'critical' || l === 'urgent' ? 'err' : l === 'high' ? 'warn' : '';
    return { rawTag, kind: 'priority', label: level, tone };
  }
  if (lower.startsWith('impact:')) {
    return { rawTag, kind: 'impact', label: `impact ${rawTag.slice('impact:'.length).trim()}`, tone: '' };
  }
  if (lower.startsWith('spawned-by:')) {
    return { rawTag, kind: 'spawned', label: 'routine', tone: '' };
  }
  return { rawTag, kind: 'label', label: rawTag, tone: '' };
}

// Priority first, then impact, then labels, then provenance.
const ORDER: Record<TagKind, number> = { priority: 0, impact: 1, label: 2, spawned: 3 };

export function orderTags(tags: readonly string[]): RenderedTag[] {
  return tags.map(classifyTag).sort((a, b) => ORDER[a.kind] - ORDER[b.kind]);
}

/** The tags that a card shows: the labels, a priority that stands out, and the impact where it decides the order. */
export const cardTags = (tags: readonly string[], byImpact = false) => orderTags(tags)
  .filter((t) => t.kind === 'label' || t.tone || (byImpact && t.kind === 'impact'));

/** The tag that a task is grouped by: its first that is a label and no priority or impact. */
export const labelTag = (tags: readonly string[]) => orderTags(tags).find((t) => t.kind === 'label')?.rawTag ?? '';
