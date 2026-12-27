// The rules of an organization that hold for the open workspace, in the tests.
import type { BoardRules, TeamRules } from '../src/api/types';
import { useRulesStore } from '../src/rules/rules';
import { NO_RULES } from '../src/rules/words';

/** Has the rules of Acme hold for the open workspace, as the stream of the server says them. */
export function underRules(rules: Partial<TeamRules>, over: Partial<BoardRules> = {}) {
  useRulesStore().here = { organization: 'Acme', owner: false, rules: { ...NO_RULES, repositories: ['github.com/acme/*'], ...rules }, lands: {}, idle: [], spent: 0, ...over };
}
