// What the commits of a release are, such as fixes and features, in words.
import type { CommitKind } from '../api/types.gen';
import { t } from '../i18n';

const [FEATURES, DOCS, TESTS] = [t('Features'), t('Docs'), t('Tests')];
const NAMES: Record<string, string> = {
  feat: FEATURES, feature: FEATURES, fix: t('Fixes'), docs: DOCS, doc: DOCS, test: TESTS, tests: TESTS, refactor: t('Refactoring'), perf: t('Performance'),
  chore: t('Chores'), build: t('Build'), ci: 'CI', style: t('Style', { as: 'of code' }), deps: t('Dependencies'), revert: t('Reverts', { as: 'commits' }),
};

/** "Features 5, Fixes 3, Other 1", or nothing where the commits name no kinds. What a repository
 * calls its commits is its own matter, so a word that has no usual name stands as it is. */
export function kindsText(kinds: CommitKind[]): string {
  if (!kinds.some((k) => k.name)) return '';
  return kinds.map((k) => `${k.name ? NAMES[k.name] ?? k.name : t('Other')} ${k.commits}`).join(t(', '));
}
