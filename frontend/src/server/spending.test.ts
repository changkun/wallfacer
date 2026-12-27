// What members spend, on the page with the rules of an organization.
import { expect, it } from 'vitest';
import type { OrganizationSpending, TeamRules } from '../api/types';
import type { RulesChange, Spending } from '../api/types.gen';
import { NO_RULES } from '../rules/words';
import { alerts, press, Refusal, wordsOf } from '../../tests/page';
import { open, words } from '../../tests/server';

const spent = (month: string, usd: number, tokens = 1200, unpriced = 0): Spending => ({ month, usd, tokens, unpriced });
const members: OrganizationSpending['members'] = [
  { id: 'ada', name: 'Ada', months: [spent('2026-12', 42.1, 3_400_000, 200_000), spent('2026-11', 7)] },
  { id: 'bo', name: 'Bo', months: [spent('2026-12', 205)] },
  { id: 'cy', name: 'Cy', months: [spent('2026-12', 0, 900, 900)] },
];

/** Ada owns Acme, and is a member of the chess club. */
async function spending(org: 'acme' | 'chess', rules: Partial<TeamRules>, answer: OrganizationSpending | Refusal) {
  const about = { ...NO_RULES, repositories: ['github.com/acme/*'], ...rules };
  let kept = { number: 1, rules: about, computers: [] };
  return open(`/o/${org}?tab=rules`, {
    [`GET /api/o/${org}/rules`]: () => kept,
    [`PUT /api/o/${org}/rules`]: ({ rules }: RulesChange) => { kept = { ...kept, number: kept.number + 1, rules: rules as TeamRules }; return null; },
    [`GET /api/o/${org}/spending`]: answer,
  });
}
const card = (name: string) => document.querySelector(`[aria-label="${name}"]`);
const rows = () => [...card('What members spend')!.querySelectorAll('.row')].map(wordsOf);

it('is told to an owner by name, with the sum, for each month', async () => {
  await spending('acme', { month_cost_usd: 200 }, { month: '2026-12', members });
  expect(rows()).toEqual([
    'Ada3.4M tokens, 200k of them without a cost$42.10 of $200.00', 'Bo1.2k tokens$205.00 of $200.00', 'Cy900 tokensCost not reported',
    'Together3.4M tokens, 201k of them without a cost$247.10',
  ]);
  expect([...document.querySelectorAll('.amount.over')].map(wordsOf)).toEqual(['$205.00 of $200.00']);
  await press('Month');
  expect([...document.querySelectorAll('[role=option]')].map(wordsOf)).toEqual(['December 2026', 'November 2026']);
  await press('November 2026', document.querySelector('[role=listbox]')!);
  expect(rows()).toEqual(['Ada1.2k tokens$7.00']);
});

it('says when nothing was spent', async () => {
  await spending('acme', {}, { month: '2027-01', members: [] });
  expect(card('What members spend')!.textContent).toMatch(/January 2027.*Nothing has been spent in this month\./);
});

it('says when it could not be loaded', async () => {
  await spending('acme', {}, new Refusal(500, 'The server is busy.'));
  expect(alerts().join()).toContain('What was spent could not be loaded. The server is busy.');
});

it('is told to a member of themselves, and that the owners see it', async () => {
  await spending('chess', {}, { month: '2026-12', members: members.slice(1, 2) });
  expect(card('What you spend')!.textContent).toContain('$205.00');
  expect(words()).toContain('The owners of Chess club see these numbers as well, and nothing of which work it was.');
});

it('is not there once an owner has it that nobody is told', async () => {
  const server = await spending('acme', {}, { month: '2026-12', members });
  await press('Owners see what each member spends');
  expect(words()).toContain('what they have said is deleted');
  expect(card('What members spend')).not.toBeNull();
  await press('Put in force');
  expect((server.sent('PUT /api/o/acme/rules') as RulesChange[])[0].rules.spending_hidden).toBe(true);
  expect(card('What members spend')).toBeNull();
});
