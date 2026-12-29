// The hooks of a workspace, and of those of its repositories that have a list of their own.
import type { Workspace } from '../api/types';
import type { FoundHook, Hook, HookMoment, Hooks } from '../api/types.gen';
import { HOOK_MOMENT } from '../lib/labels';

export type HooksPatch = { hooks: Hooks } | { hooks_of: Record<string, Hooks> };

/**
 * When a working copy is made. Its hooks get the copy ready for what runs there: each once, and
 * again when one of its files has changed.
 */
export const CHECKOUT: HookMoment = 'made';

/** Once the work is with others. No agent sees what a command prints then, so it can have secrets. */
export const isAfter = (moment: HookMoment) => moment === 'landed' || moment === 'released';

/** Whether a version tag makes a release somewhere in the workspace. Nothing else has hooks after it. */
const releases = ({ shipping, shipping_of }: Workspace) => [shipping, ...Object.values(shipping_of)].some((s) => s.release === 'tag');

/** The moments at which something can run in a workspace, or is set to. */
export const momentsOf = (workspace: Workspace): HookMoment[] => (Object.keys(HOOK_MOMENT) as HookMoment[]).filter((m) => m !== 'released' || releases(workspace)
  || [workspace.hooks, ...Object.values(workspace.hooks_of)].some((hooks) => hooks[m]?.length));

/** What an agent does, and not a command. */
export const isInstruction = (hook: Hook) => !!hook.ask;

export const labelOf = (hook: Hook) => hook.name || hook.run || (hook.ask ?? '').split('\n')[0];

/** The list that a repository has for itself, or undefined where it follows the workspace. */
export const ownList = (workspace: Workspace, folder: string, moment: HookMoment): Hook[] | undefined => workspace.hooks_of[folder]?.[moment];

/** What runs in a repository at a moment, or in all of them without one. */
export const listOf = (workspace: Workspace, folder: string, moment: HookMoment): Hook[] => ownList(workspace, folder, moment) ?? workspace.hooks[moment] ?? [];

/** The review in a list of hooks, which a person sets apart from the others. */
export const reviewIn = (list: readonly Hook[]): Hook | undefined => list.find((hook) => hook.review);

/** A list with this review and no other. It comes last, because it takes the longest. */
export const withReview = (list: readonly Hook[], review?: Hook): Hook[] => [...list.filter((hook) => !hook.review), ...(review ? [review] : [])];

/** What to save so that a list counts for a repository, or for the workspace without one. */
export function withList(workspace: Workspace, folder: string, moment: HookMoment, list: Hook[]): HooksPatch {
  if (!folder) return { hooks: { ...workspace.hooks, [moment]: list } };
  return { hooks_of: { ...workspace.hooks_of, [folder]: { ...workspace.hooks_of[folder], [moment]: list } } };
}

/** What to save so that a repository follows the workspace again. */
export function withoutList(workspace: Workspace, folder: string, moment: HookMoment): HooksPatch {
  const { [moment]: _, ...others } = workspace.hooks_of[folder] ?? {};
  return { hooks_of: { ...workspace.hooks_of, [folder]: others } };
}

/** Where a suggestion for a repository is saved: for the workspace when that has only one. */
const placeOf = (workspace: Workspace, { folder }: FoundHook) => (workspace.folders.length > 1 ? folder : '');

/** The suggestions that a workspace does not have yet. */
export const missingIn = (workspace: Workspace, found: readonly FoundHook[]) => found.filter((f) => !listOf(workspace, placeOf(workspace, f), f.moment)
  .some((h) => h.run === f.hook.run && (h.within ?? '') === (f.hook.within ?? '')));

/** What to save so that suggestions run. */
export function withFound(workspace: Workspace, found: readonly FoundHook[]): HooksPatch {
  const after = found.reduce((now: Workspace, f) => {
    const place = placeOf(now, f);
    return { ...now, ...withList(now, place, f.moment, [...listOf(now, place, f.moment), f.hook]) };
  }, workspace);
  return workspace.folders.length > 1 ? { hooks_of: after.hooks_of } : { hooks: after.hooks };
}

/** The hook as it is saved: without the spaces around what was typed, and without what says nothing. */
export function tidied(hook: Hook): Hook {
  const said = Object.entries(hook).map(([name, value]) => [name, typeof value === 'string' ? value.trim() : value]).filter(([, value]) => (Array.isArray(value) ? value.length : value));
  return Object.fromEntries(said) as Hook;
}
