// The steps between finished work and its release, what can be chosen for each, and what the
// repositories of a workspace suggest.
import type { Workspace } from '../api/types';
import type { Hooks, Shipping, ShippingLand, ShippingProposal, ShippingReason, ShippingWhen } from '../api/types.gen';
import { withList } from '../hooks/hooks';

export type Proposal = ShippingProposal;

/** What follows "Changes are merged", where a rule of an organization is told of. */
export const LANDS: Record<ShippingLand, string> = {
  here: 'on this computer', push: 'by push', pull: 'by pull request', pull_auto: 'by pull request with auto-merge',
};

interface Choice { name: string; does: string }

export const MERGE: Record<ShippingLand, Choice> = {
  here: { name: 'Local', does: 'Into your local branch. Nothing is pushed.' },
  push: { name: 'Push', does: 'Into your local branch, which is pushed.' },
  pull: { name: 'Pull request', does: 'You merge the pull request.' },
  pull_auto: { name: 'Auto-merge', does: 'GitHub merges the pull request when it is ready.' },
};
export const RELEASE: Record<ShippingWhen, Choice> = {
  none: { name: 'None', does: 'Nothing is released from here.' },
  tag: { name: 'Tag', does: 'You choose a version, and its tag is pushed.' },
  landing: { name: 'Every merge', does: 'Each merge is deployed or published automatically.' },
};
/** The choices for a list to choose from. */
export const optionsOf = <V extends string>(choices: Record<V, Choice>) =>
  (Object.entries(choices) as [V, Choice][]).map(([value, { name, does }]) => ({ value, label: name, hint: does }));

/** "make check → Pull request → Tag" */
export const wayOf = ({ shipping, check }: Pick<Offer, 'shipping' | 'check'>) =>
  [check, MERGE[shipping.land].name, shipping.release === 'none' ? '' : RELEASE[shipping.release].name].filter(Boolean).join(' → ');

const FOUND: Record<Exclude<ShippingReason, 'organization'>, string> = {
  pull_only: 'pull requests only', queue: 'merge queue', tags: 'version tags', deploys: 'deployed with every merge',
};

/** Why it is suggested: "Found in web: merge queue, version tags (v0.8.0)" */
export function found({ names, reasons }: Pick<Offer, 'names' | 'reasons'>, tag?: string): string {
  if (reasons.includes('organization')) return 'From your organization';
  const all = reasons.flatMap((r) => (r === 'organization' ? [] : [`${FOUND[r]}${r === 'tags' && tag ? ` (${tag})` : ''}`]));
  return `Found${names.length ? ` in ${names.join()}` : ''}: ${all.join(', ')}`;
}

type Choices = { shipping: Shipping } | { shipping_of: Record<string, Shipping> };
/** What a person takes or changes. The check is one more hook before a merge. */
export type Patch = Choices & { check?: string };
/** What is saved in the workspace for it. */
export function changeOf({ check, ...choices }: Patch, workspace: Workspace): Choices & { hooks?: Hooks } {
  return check ? { ...choices, ...withList(workspace, '', 'landing', [...workspace.hooks.landing ?? [], { run: check }]) } : choices;
}

export interface Offer {
  /** The repositories it is for, or none when it is for the whole workspace. */
  names: string[];
  reasons: ShippingReason[];
  shipping: Shipping;
  check?: string;
  patch: Patch;
}

export const same = (a: Shipping, b: Shipping) => a.land === b.land && a.release === b.release && a.command === b.command;
const forAll = (reasons: ShippingReason[], shipping: Shipping, check?: string): Offer => ({ names: [], reasons, shipping, check, patch: { shipping, check } });

/**
 * What to offer the person: one thing when all repositories say the same, else one for each.
 * What the organization proposes comes first, and what a repository proposes as well is not
 * offered twice.
 */
export function offersOf(proposals: Proposal[], workspace: Workspace): Offer[] {
  const whole = proposals.filter((p) => !p.folder);
  const own = proposals.filter((p) => p.folder && (workspace.shipping_of[p.folder] || !whole.some((w) => same(w.shipping, p.shipping))));
  const [first] = own;
  const agreed = first && own.length === workspace.folders.length && own.every((p) => same(p.shipping, first.shipping));
  return [
    ...whole.map((p) => forAll(p.reasons, p.shipping, p.check)),
    ...(agreed ? [forAll([...new Set(own.flatMap((p) => p.reasons))], first.shipping)] : own.map((p) => ({
      names: [p.name], reasons: p.reasons, shipping: p.shipping, patch: { shipping_of: { ...workspace.shipping_of, [p.folder]: p.shipping } },
    }))),
  ];
}
