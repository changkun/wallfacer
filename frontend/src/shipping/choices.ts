// How a workspace ships, in words, and what its repositories propose for it.
import type { Full, Workspace } from '../api/types';
import type { Shipping, ShippingLand, ShippingProposal, ShippingReason, ShippingWhen } from '../api/types.gen';

export type Proposal = Full<ShippingProposal>;

/** What follows "Work lands". */
export const LANDS: Record<ShippingLand, string> = {
  here: 'on this computer', push: 'by a push', pull: 'by a pull request', pull_auto: 'by a pull request that merges itself',
};
export const RELEASES: Record<ShippingWhen, string> = {
  none: 'Nothing is released', landing: 'Each landing is released', tag: 'A tag is a release',
};
const FOUND: Record<ShippingReason, string> = {
  pull_only: 'the branch takes pull requests only', queue: 'the branch has a merge queue',
  tags: 'a version tag starts a workflow', deploys: 'most commits are deployed', organization: 'your organization ships like this',
};

const all = <T extends string>(names: Record<T, string>) => (Object.keys(names) as T[]).map((value) => ({ value, label: names[value] }));
export const LAND_OPTIONS = all(LANDS);
export const RELEASE_OPTIONS = all(RELEASES);

/** "The branch takes pull requests only, and a version tag starts a workflow." */
export function found(reasons: ShippingReason[]): string {
  const text = reasons.map((r) => FOUND[r]).join(', and ');
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

/** What the choices say, as one reads them. */
export function sentence(s: Shipping): string {
  const by = s.release === 'tag' && s.command ? `, made by ${s.command}` : '';
  return `Work lands ${LANDS[s.land]}${s.check ? ` after ${s.check}` : ''}. ${RELEASES[s.release]}${by}.`;
}

export interface Offer {
  /** The repositories it is for, or none when it is for the whole workspace. */
  names: string[];
  reasons: ShippingReason[];
  shipping: Shipping;
  /** What is saved when the person takes it. */
  patch: { shipping: Shipping } | { shipping_of: Record<string, Shipping> };
}

export const same = (a: Shipping, b: Shipping) => sentence(a) === sentence(b);
export const forAll = (reasons: ShippingReason[], shipping: Shipping): Offer => ({ names: [], reasons, shipping, patch: { shipping } });

/**
 * What to ask the person: one thing when all repositories say the same, else one for each.
 * What the organization proposes comes first, and what a repository proposes as well is not
 * asked twice.
 */
export function offersOf(proposals: Proposal[], workspace: Workspace): Offer[] {
  const whole = proposals.filter((p) => !p.folder);
  const own = proposals.filter((p) => p.folder && (workspace.shipping_of?.[p.folder] || !whole.some((w) => same(w.shipping, p.shipping))));
  const [first] = own;
  const agreed = first && own.length === workspace.folders.length && own.every((p) => same(p.shipping, first.shipping));
  return [
    ...whole.map((p) => forAll(p.reasons, p.shipping)),
    ...(agreed ? [forAll([...new Set(own.flatMap((p) => p.reasons))], first.shipping)] : own.map((p) => ({
      names: [p.name], reasons: p.reasons, shipping: p.shipping, patch: { shipping_of: { ...workspace.shipping_of, [p.folder]: p.shipping } },
    }))),
  ];
}
