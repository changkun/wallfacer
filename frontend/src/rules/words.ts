// The rules of an organization, in words. Where one is chosen and where one is read, it is
// called the same.
import type { TeamRules } from '../api/types';
import type { ModelAccount, RuleAlone, RuleLand, RuleName, RuleReview } from '../api/types.gen';
import { cost } from '../lib/format';
import { ACCOUNT } from '../lib/labels';

/** What follows "Work lands". */
export const LANDS: Record<RuleLand, string> = { pull: 'by a pull request', pull_merged: 'by a pull request that somebody merges', push: 'by a push' };
export const LOOKS: Record<RuleReview, string> = { agent: 'an agent', person: 'another person' };
/** What follows "Wallfacer may". */
export const MAY: Record<RuleAlone, string> = { nothing: 'nothing', start: 'start tasks', judge: 'all but accept work' };

/**
 * The rules for which a person can have a reason to do it anyway, unless an owner says that
 * none counts. Another person looks at the work on the host, which has a button of its own.
 */
const excusable = (r: TeamRules): RuleName[] => [
  ...(r.review === 'person' ? [] : ['land' as const]), ...(r.review === 'agent' ? ['review' as const] : []), 'task_cost', 'month_cost', 'release',
];
export const allows = (r: TeamRules, rule: RuleName) => excusable(r).includes(rule) && !r.firm.includes(rule);

export const NO_RULES: TeamRules = {
  repositories: [], except: [], look_at: [], accounts: [], task_cost_usd: 0, month_cost_usd: 0, owners_release: false, recorded: false, firm: [], spending_hidden: false,
};

export interface Sentence {
  rule: RuleName;
  text: string;
  /** Whether nobody can do it anyway. */
  firm: boolean;
}

const all = (names: string[], word = 'and') => (names.length < 2 ? names.join() : `${names.slice(0, -1).join(', ')} ${word} ${names.at(-1)}`);
export const accountsOf = (accounts: ModelAccount[]) => all(accounts.map((a) => (a === 'others' ? 'other providers' : ACCOUNT[a])));

/** What has been said, one sentence for each rule. */
export function sentences(r: TeamRules): Sentence[] {
  const said: [RuleName, string | false | undefined][] = [
    ['land', r.land && `Work lands ${LANDS[r.land]}`],
    ['review', r.review && (r.review === 'agent' ? 'An agent looks at work before it lands' : 'Another person approves work before it lands')],
    ['look', r.look_at.length > 0 && `Somebody looks at each change in ${all(r.look_at, 'or')}`],
    ['alone', r.alone && { nothing: 'Nothing starts without a person', start: 'Wallfacer may start tasks by itself, and people judge the work', judge: 'Wallfacer may do all by itself but accept work' }[r.alone]],
    ['accounts', r.accounts.length > 0 && `Code goes only to the models of ${accountsOf(r.accounts)}`],
    ['task_cost', r.task_cost_usd > 0 && `A task costs at most ${cost(r.task_cost_usd)}`],
    ['month_cost', r.month_cost_usd > 0 && `A member spends at most ${cost(r.month_cost_usd)} in a month`],
    ['release', r.owners_release && 'Only owners make releases'],
    ['record', r.recorded && 'Each commit says who accepted it'],
  ];
  return said.flatMap(([rule, text]) => (text ? [{ rule, text, firm: excusable(r).includes(rule) && r.firm.includes(rule) }] : []));
}

/** Which repositories they are about. */
export const about = ({ repositories, except }: TeamRules) => `${all(repositories)}${except.length ? `, without ${all(except)}` : ''}`;

const lines = (text: string[]) => [...new Set(text.map((l) => l.trim()).filter(Boolean))];

/** What is sent of what an owner has written, always in the same order, so that two can be compared. */
export function tidy(r: TeamRules): TeamRules {
  return {
    repositories: lines(r.repositories), except: lines(r.except), land: r.land, review: r.review, alone: r.alone, look_at: lines(r.look_at),
    accounts: r.accounts, task_cost_usd: r.task_cost_usd, month_cost_usd: r.month_cost_usd, owners_release: r.owners_release, recorded: r.recorded,
    firm: sentences(r).filter((s) => s.firm).map((s) => s.rule), spending_hidden: r.spending_hidden,
  };
}
