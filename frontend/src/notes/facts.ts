// What the pages of the notes say about the values of the server.
import { t } from '../i18n';
import type { Way } from '../shipping/way';
import type { Proposal } from './server';

/** A proposal that nobody has decided about, or whose task is gone. */
export const isOpen = (p: Proposal, taskIsGone: (id: string) => boolean) => !p.dismissed && !p.spec && (!p.task || taskIsGone(p.task));

/** How far the work of a task has come on its way to its users: "On main", "Released in v0.8.0". */
export function farOf(ways: Way[]): string {
  return [...new Set(ways.map(({ stages, branch, pull }) => {
    const done = (name: string) => stages.find((s) => s.name === name && s.state === 'done');
    const released = done('released');
    if (released) return released.of ? t('Released in {0}', released.of) : t('Released');
    if (done('branch')) return t('On {0}', branch);
    return pull ? t('Pull request #{0}', pull.number) : '';
  }).filter(Boolean))].join(t(', '));
}
