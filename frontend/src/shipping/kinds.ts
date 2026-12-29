// What the commits of a release are, such as fixes and features, in words.
import type { CommitKind } from '../api/types.gen';

const NAMES: Record<string, string> = {
  feat: 'Features', feature: 'Features', fix: 'Fixes', docs: 'Docs', doc: 'Docs', test: 'Tests', tests: 'Tests', refactor: 'Refactoring', perf: 'Performance',
  chore: 'Chores', build: 'Build', ci: 'CI', style: 'Style', deps: 'Dependencies', revert: 'Reverts',
};

/** "Features 5, Fixes 3, Other 1", or nothing where the commits name no kinds. What a repository
 * calls its commits is its own matter, so a word that has no usual name stands as it is. */
export function kindsText(kinds: CommitKind[]): string {
  if (!kinds.some((k) => k.name)) return '';
  return kinds.map((k) => `${k.name ? NAMES[k.name] ?? k.name : 'Other'} ${k.commits}`).join(', ');
}
