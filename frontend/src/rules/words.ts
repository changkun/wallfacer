// The rules of an organization, in words. Where one is chosen and where one is read, it is
// called the same.
import type { TeamRules } from '../api/types';
import type { ModelAccount, RuleAlone, RuleLand, RuleName, RuleReview } from '../api/types.gen';
import { ACCOUNT } from '../lib/labels';

/** What follows "Changes are merged". */
export const LANDS: Record<RuleLand, string> = { pull: 'by pull request', pull_merged: 'by a person in a pull request', push: 'by direct push' };
export const LOOKS: Record<RuleReview, string> = { agent: 'by an agent', person: 'by another person' };
/** What follows "Automation may". */
export const MAY: Record<RuleAlone, string> = { nothing: 'do nothing', start: 'start tasks', judge: 'do everything except accept work' };

/**
 * The rules for which a person can have a reason to do it anyway, unless an owner says that
 * none counts. Another person looks at the work on the host, which has a button of its own.
 */
const excusable = (r: TeamRules): RuleName[] => [
  ...(r.review === 'person' ? [] : ['land' as const]), ...(r.review === 'agent' ? ['review' as const] : []), 'release',
];
export const allows = (r: TeamRules, rule: RuleName) => excusable(r).includes(rule) && !r.firm.includes(rule);

export const NO_RULES: TeamRules = {
  repositories: [], except: [], look_at: [], accounts: [], owners_release: false, recorded: false, firm: [], spending_hidden: false,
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
    ['land', r.land && `Changes are merged ${LANDS[r.land]}`],
    ['review', r.review && (r.review === 'agent' ? 'An agent reviews changes before they are merged' : 'Another person approves changes before they are merged')],
    ['look', r.look_at.length > 0 && `A person reviews changes in ${all(r.look_at, 'or')}`],
    ['alone', r.alone && { nothing: 'No automation', start: 'Automation may start tasks, people review them', judge: 'Automation may do everything except accept work' }[r.alone]],
    ['accounts', r.accounts.length > 0 && `Only models from ${accountsOf(r.accounts)}`],
    ['release', r.owners_release && 'Only owners can release'],
    ['record', r.recorded && 'Commits record who accepted the work'],
  ];
  return said.flatMap(([rule, text]) => (text ? [{ rule, text, firm: excusable(r).includes(rule) && r.firm.includes(rule) }] : []));
}

/** Which repositories they are about. */
export const about = ({ repositories, except }: TeamRules) => `${all(repositories)}${except.length ? `, except ${all(except)}` : ''}`;

const lines = (text: string[]) => [...new Set(text.map((l) => l.trim()).filter(Boolean))];

/** What is sent of what an owner has written, always in the same order, so that two can be compared. */
export function tidy(r: TeamRules): TeamRules {
  return {
    repositories: lines(r.repositories), except: lines(r.except), land: r.land, review: r.review, alone: r.alone, look_at: lines(r.look_at),
    accounts: r.accounts, owners_release: r.owners_release, recorded: r.recorded,
    firm: sentences(r).filter((s) => s.firm).map((s) => s.rule), spending_hidden: r.spending_hidden,
  };
}
