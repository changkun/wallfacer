// The rules of an organization: an owner writes them, and the others read them.
import { expect, it } from 'vitest';
import type { OrganizationRules, TeamRules } from '../api/types';
import type { RulesChange } from '../api/types.gen';
import { NO_RULES } from '../rules/words';
import { alerts, control, field, fill, press, Refusal, textIn, wordsOf } from '../../tests/page';
import { open, words } from '../../tests/server';

const about = { repositories: ['github.com/acme/*'] };
const computer = (over: Partial<OrganizationRules['computers'][number]> = {}) => ({
  id: 'c1', name: 'studio', person: 'Bo', version: '0.9.0', current: true, seen: new Date().toISOString(), ...over,
});

/** Ada owns Acme, and is a member of the chess club. */
async function rules(org: 'acme' | 'chess', said: Partial<TeamRules>, { computers = [], refusal }: { computers?: OrganizationRules['computers']; refusal?: Refusal } = {}) {
  const at = `/api/o/${org}/rules`;
  let kept = { number: Object.keys(said).length ? 4 : 0, rules: { ...NO_RULES, ...said } as TeamRules, computers };
  const server = await open(`/o/${org}?tab=rules`, {
    [`GET ${at}`]: () => kept,
    [`GET /api/o/${org}/spending`]: { month: '2026-12', members: [] },
    [`PUT ${at}`]: ({ rules }: RulesChange) => {
      if (refusal) return refusal;
      kept = { ...kept, number: kept.number + 1, rules: rules as TeamRules };
      return null;
    },
  });
  return () => server.sent(`PUT ${at}`) as RulesChange[];
}
/** Chooses an option of a list. */
async function choose(name: string, option: string) {
  await press(name);
  await press(option, document.querySelector('[role=listbox]')!);
}

it('are written by an owner, and hold with a press', async () => {
  const sent = await rules('acme', {});
  expect(document.body.textContent).not.toContain('Put in force');
  await fill(field('The rules are about'), 'github.com/acme/*\n\n  github.com/acme-labs/tool ');
  await fill(field('Left out'), 'github.com/acme/playground');
  await choose('It lands on the main branch', 'By a pull request that somebody merges');
  await choose('Before it lands, it is looked at by', 'An agent');
  await choose('Without a person, Wallfacer may', 'Start tasks');
  await fill(field('A person always looks at changes in'), 'migrations/');
  await press('Claude');
  await press('Other providers');
  await fill(field('A task costs at most'), '5');
  await fill(field('A member spends in a month at most'), '200.5');
  await press('Only owners make releases');
  await press('Each commit says who accepted it');
  expect(sent()).toEqual([]);
  expect(words()).toContain('Nobody follows your changes yet.');
  await press('Put in force');
  expect(sent()).toEqual([{ number: 0, rules: {
    repositories: ['github.com/acme/*', 'github.com/acme-labs/tool'], except: ['github.com/acme/playground'], land: 'pull_merged', review: 'agent', alone: 'start', look_at: ['migrations/'],
    accounts: ['claude', 'others'], task_cost_usd: 5, month_cost_usd: 200.5, owners_release: true, recorded: true, firm: [], spending_hidden: false,
  } }]);
  expect(document.body.textContent).not.toContain('Put in force');
});

it('say nothing again when what was chosen is taken out', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', accounts: ['claude'], task_cost_usd: 5, firm: ['land'] });
  await choose('It lands on the main branch', 'Not said');
  await press('Claude');
  await fill(field('A task costs at most'), '');
  await press('Put in force');
  expect(sent()).toEqual([{ number: 4, rules: { ...NO_RULES, ...about } }]);
});

it('have an exception, unless an owner says that there is none', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', alone: 'nothing', accounts: ['claude'], recorded: true });
  expect([...document.querySelectorAll('[aria-label$=": exceptions"]')].map(wordsOf)).toEqual(['A person can do it anyway, with a reason']);
  await choose('It lands on the main branch: exceptions', 'Without exception');
  await press('Put in force');
  expect(sent()[0].rules.firm).toEqual(['land']);
  await choose('It lands on the main branch: exceptions', 'A person can do it anyway, with a reason');
  await press('Put in force');
  expect(sent()[1].rules.firm).toEqual([]);
  // The host has the approval of another person, and the button to do without.
  await choose('Before it lands, it is looked at by', 'Another person');
  expect(document.querySelectorAll('[aria-label$=": exceptions"]')).toHaveLength(0);
});

it('cannot ask for another person where there is no pull request to look at', async () => {
  await rules('acme', { ...about, land: 'push' });
  await press('Before it lands, it is looked at by');
  const other = () => control(/^Another person/, document.querySelector('[role=listbox]')!);
  expect(other().getAttribute('aria-disabled')).toBe('true');
  expect(other().textContent).toContain('Needs pull requests');
  await press('An agent', document.querySelector('[role=listbox]')!);
  await choose('It lands on the main branch', 'By a pull request');
  await choose('Before it lands, it is looked at by', 'Another person');
  await press('It lands on the main branch');
  expect(control(/^By a push/, document.querySelector('[role=listbox]')!).getAttribute('aria-disabled')).toBe('true');
});

it('are kept as they were written when the server does not take them, and can be discarded', async () => {
  await rules('acme', { ...about }, { refusal: new Refusal(409, 'Somebody else has changed the rules meanwhile.', 'rules_changed') });
  await fill(field('Left out'), 'github.com/acme/playground');
  await press('Put in force');
  expect(alerts().join()).toContain('Somebody else has changed the rules meanwhile.');
  expect(textIn(field('Left out'))).toBe('github.com/acme/playground');
  await press('Discard');
  expect(textIn(field('Left out'))).toBe('');
  expect(document.body.textContent).not.toContain('Put in force');
});

it('say which computers have them', async () => {
  await rules('acme', { ...about }, { computers: [computer(), computer({ id: 'c2', name: 'attic', current: false }), computer({ id: 'c3', name: 'old', version: '', current: false })] });
  const card = document.querySelector('[aria-label="Computers"]')!;
  expect([...card.querySelectorAll('.row')].map((r) => r.textContent)).toEqual([
    expect.stringMatching(/^studio · BoWallfacer 0\.9\.0 · connected .*Has the rules$/),
    expect.stringMatching(/^attic · BoWallfacer 0\.9\.0 · connected .*Has earlier rules$/),
    expect.stringMatching(/^old · BoIts Wallfacer is too old for rules.*Does not know the rules$/),
  ]);
});

it('are read by a member, who cannot change them, with their own computers', async () => {
  await rules('chess', {
    ...about, except: ['github.com/acme/playground'], land: 'pull_merged', review: 'person', alone: 'nothing', look_at: ['migrations/', '*.sql'], accounts: ['claude', 'others'],
    task_cost_usd: 5, month_cost_usd: 200, owners_release: true, recorded: true, firm: ['task_cost', 'review'],
  }, { computers: [computer()] });
  const card = document.querySelector('[aria-label="Rules"]')!;
  expect(words()).toContain('An owner has said this about github.com/acme/*, without github.com/acme/playground.');
  expect([...card.querySelectorAll('li')].map(wordsOf)).toEqual([
    'Work lands by a pull request that somebody merges', 'Another person approves work before it lands', 'Somebody looks at each change in migrations/ or *.sql', 'Nothing starts without a person',
    'Code goes only to the models of Claude and other providers', 'A task costs at most $5.00, without exception', 'A member spends at most $200.00 in a month', 'Only owners make releases', 'Each commit says who accepted it',
  ]);
  expect(card.querySelector('input, button, textarea')).toBeNull();
  expect(document.querySelector('[aria-label="Your computers"]')!.textContent).not.toContain('Bo');
});

it('are not there for an organization that has none', async () => {
  await rules('chess', {});
  expect(words()).toContain('Chess club has no rules.');
  expect(words()).not.toContain('Your computers');
});
