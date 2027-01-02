// The programs that make the app of a workspace, while a person writes them down.
import type { AppProgram } from '../api/types.gen';
import { basename } from '../lib/paths';

/** Where a program runs, as short as it is still clear: "website/frontend". */
export const placeOf = ({ folder, within }: Pick<AppProgram, 'folder' | 'within'>) => [basename(folder), within].filter(Boolean).join('/');

/** One more program, with a name that no other has. */
export function another(programs: readonly AppProgram[], folders: readonly string[]): AppProgram {
  const names = new Set(programs.map((p) => p.name));
  let name = 'app';
  for (let n = 2; names.has(name); n++) name = `app${n}`;
  return { name, folder: folders[0] ?? '', within: '', start: '', variables: '' };
}

/** The programs without the spaces around what was typed. */
export const tidied = (programs: readonly AppProgram[]): AppProgram[] => programs.map((p) => ({
  ...p, name: p.name.trim(), within: p.within.trim(), start: p.start.trim(), variables: p.variables.trim(),
}));

/** How many characters of an output an agent needs to see at most. */
const MOST = 4000;

/** The end of an output for the agent, in whole lines. */
export function endOf(output: string): string {
  const text = output.trimEnd();
  if (text.length <= MOST) return text;
  const end = text.slice(-MOST);
  return end.slice(end.indexOf('\n') + 1);
}

/** The output as a block of Markdown, whatever backticks it has. */
export function quoted(output: string): string {
  const longest = Math.max(2, ...(output.match(/`+/g) ?? []).map((run) => run.length));
  const fence = '`'.repeat(longest + 1);
  return `${fence}\n${output}\n${fence}`;
}
