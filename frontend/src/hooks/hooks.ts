// The hooks of a workspace, and of those of its repositories that have a list of their own.
import type { Workspace } from '../api/types';
import type { Hook, HookMoment, Hooks } from '../api/types.gen';

export type HooksPatch = { hooks: Hooks } | { hooks_of: Record<string, Hooks> };

/** The time that the server gives a hook without a limit of its own. */
export const USUAL_MINUTES = 30;

export const labelOf = (hook: Hook) => hook.name || hook.run;

/** The list that a repository has for itself, or undefined where it follows the workspace. */
export const ownList = (workspace: Workspace, folder: string, moment: HookMoment): Hook[] | undefined => workspace.hooks_of[folder]?.[moment];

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

/** The hook as it is saved: without the spaces around what was typed, and without what says nothing. */
export function tidied(hook: Hook): Hook {
  const said = Object.entries(hook).map(([name, value]) => [name, typeof value === 'string' ? value.trim() : value]).filter(([, value]) => value);
  return { run: '', ...Object.fromEntries(said) as Partial<Hook> };
}
