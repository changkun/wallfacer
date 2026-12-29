// The steps between finished work and its release, what can be chosen for each, and what the
// repositories of a workspace suggest.
import type { Workspace } from '../api/types';
import type { Hooks, Shipping, ShippingLand, ShippingProposal, ShippingReason, ShippingWhen } from '../api/types.gen';
import { withList } from '../hooks/hooks';
import type { IconName } from '../ui/icons';

export type Proposal = ShippingProposal;

/** What follows "Changes are merged", where a rule of an organization is told of. */
export const LANDS: Record<ShippingLand, string> = {
  here: 'on this computer', push: 'by push', pull: 'by pull request', pull_auto: 'by pull request with auto-merge',
};

export interface Choice { icon: IconName; name: string; does: string }

export const MERGE: Record<ShippingLand, Choice> = {
  here: { icon: 'branch', name: 'On this computer', does: 'Merges into your local branch. Nothing is pushed.' },
  push: { icon: 'up', name: 'Push', does: 'Merges into your local branch and pushes it.' },
  pull: { icon: 'pull', name: 'Pull request', does: 'Opens a pull request that you merge.' },
  pull_auto: { icon: 'automation', name: 'Auto-merge', does: 'Opens a pull request. GitHub merges it when it is ready.' },
};
export const RELEASE: Record<ShippingWhen, Choice> = {
  none: { icon: 'minus', name: 'No releases', does: 'Wallfacer does not release anything.' },
  tag: { icon: 'tag', name: 'Version tag', does: 'Pushes a tag for the version you choose.' },
  landing: { icon: 'shipping', name: 'Every merge', does: 'Each merge is deployed or published automatically.' },
};

const FOUND: Record<Exclude<ShippingReason, 'organization'>, string> = {
  pull_only: 'takes pull requests only', queue: 'has a merge queue', tags: 'is released by version tags', deploys: 'is deployed with every merge',
};

/** "This repository is released by version tags (v0.8.0)." */
export function found({ names, reasons }: Pick<Offer, 'names' | 'reasons'>, tag: string | undefined, several: boolean): string {
  if (reasons.includes('organization')) return 'Your organization suggests this setup.';
  const says = reasons.flatMap((r) => (r === 'organization' ? [] : [`${FOUND[r]}${r === 'tags' && tag ? ` (${tag})` : ''}`]));
  return `${names.join() || (several ? 'Each repository' : 'This repository')} ${says.join(' and ')}.`;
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
