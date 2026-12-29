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
  let kept = { number: Object.keys(said).length ? 4 : 0, rules: { ...NO_RULES, ...said } as TeamRules, computers };
  const server = await open(`/o/${org}?tab=rules`, {
    'GET /api/o/{org}/rules': () => kept,
    'GET /api/o/{org}/spending': { month: '2026-12', members: [] },
    'PUT /api/o/{org}/rules': ({ rules }: RulesChange) => {
      if (refusal) return refusal;
      kept = { ...kept, number: kept.number + 1, rules: rules as TeamRules };
      return null;
    },
  });
  return () => server.sent(`PUT /api/o/${org}/rules`) as RulesChange[];
}
/** Chooses an option of a list. */
async function choose(name: string, option: string | RegExp) {
  await press(name);
  await press(option, document.querySelector('[role=listbox]')!);
}

it('are written by an owner, and hold with a press', async () => {
  const sent = await rules('acme', {});
  expect(document.body.textContent).not.toContain('Unsaved changes');
  await fill(field('Include'), 'github.com/acme/*\n\n  github.com/acme-labs/tool ');
  await fill(field('Exclude'), 'github.com/acme/playground');
  await choose('Merge', /^By person/);
  await choose('Review', 'Agent');
  await choose('Automation', 'Start');
  await fill(field('Files'), 'migrations/');
  await press('Claude');
  await press('Other providers');
  await choose('Release', 'Owners');
  await press('Approval');
  expect(sent()).toEqual([]);
  expect(words()).toContain('Unsaved changes');
  await press('Save');
  expect(sent()).toEqual([{ number: 0, rules: {
    repositories: ['github.com/acme/*', 'github.com/acme-labs/tool'], except: ['github.com/acme/playground'], land: 'pull_merged', review: 'agent', alone: 'start', look_at: ['migrations/'],
    accounts: ['claude', 'others'], owners_release: true, recorded: true, firm: [], spending_hidden: false,
  } }]);
  expect(document.body.textContent).not.toContain('Unsaved changes');
});

it('allow all models until some are chosen, and again with one press', async () => {
  const sent = await rules('acme', { ...about, accounts: ['claude', 'openai'] });
  const pressed = () => [...document.querySelectorAll('[aria-label="Models"] [aria-pressed="true"]')].map(wordsOf);
  expect(pressed()).toEqual(['Claude', 'OpenAI']);
  await press('All');
  expect(pressed()).toEqual(['All']);
  await press('Save');
  expect(sent()[0].rules.accounts).toEqual([]);
});

it('say nothing again when what was chosen is taken out', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', accounts: ['claude'], firm: ['land'] });
  await choose('Merge', 'No rule');
  await press('Claude');
  await press('Save');
  expect(sent()).toEqual([{ number: 4, rules: { ...NO_RULES, ...about } }]);
});

it('have an exception, unless an owner says that there is none', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', alone: 'nothing', accounts: ['claude'], recorded: true });
  expect([...document.querySelectorAll('[aria-label$=": exceptions"]')].map(wordsOf)).toEqual(['Exceptions']);
  await choose('Merge: exceptions', 'No exceptions');
  await press('Save');
  expect(sent()[0].rules.firm).toEqual(['land']);
  await choose('Merge: exceptions', 'Exceptions');
  await press('Save');
  expect(sent()[1].rules.firm).toEqual([]);
  // The host has the approval of another person, and the button to do without.
  await choose('Review', 'Person');
  expect(document.querySelectorAll('[aria-label$=": exceptions"]')).toHaveLength(0);
});

it('cannot ask for another person where there is no pull request to look at', async () => {
  await rules('acme', { ...about, land: 'push' });
  await press('Review');
  const other = () => control(/^Person/, document.querySelector('[role=listbox]')!);
  expect(other().getAttribute('aria-disabled')).toBe('true');
  expect(other().textContent).toContain('Requires a pull request');
  await press('Agent', document.querySelector('[role=listbox]')!);
  await choose('Merge', 'Pull request');
  await choose('Review', 'Person');
  await press('Merge');
  expect(control(/^Push/, document.querySelector('[role=listbox]')!).getAttribute('aria-disabled')).toBe('true');
});

it('are kept as they were written when the server does not take them, and can be discarded', async () => {
  await rules('acme', { ...about }, { refusal: new Refusal(409, 'Somebody else has changed the rules meanwhile.', 'rules_changed') });
  await fill(field('Exclude'), 'github.com/acme/playground');
  await press('Save');
  expect(alerts().join()).toContain('Somebody else has changed the rules meanwhile.');
  expect(textIn(field('Exclude'))).toBe('github.com/acme/playground');
  await press('Discard');
  expect(textIn(field('Exclude'))).toBe('');
  expect(document.body.textContent).not.toContain('Unsaved changes');
});

it('say which computers have them', async () => {
  await rules('acme', { ...about }, { computers: [computer(), computer({ id: 'c2', name: 'attic', current: false }), computer({ id: 'c3', name: 'old', version: '', current: false })] });
  const card = document.querySelector('[aria-label="Computers"]')!;
  expect([...card.querySelectorAll('.row')].map((r) => r.textContent)).toEqual([
    expect.stringMatching(/^studio · BoWallfacer 0\.9\.0 · last seen .*Up to date$/),
    expect.stringMatching(/^attic · BoWallfacer 0\.9\.0 · last seen .*Outdated rules$/),
    expect.stringMatching(/^old · BoUpdate Wallfacer there.*No rules$/),
  ]);
});

it('are read by a member, who cannot change them, with their own computers', async () => {
  await rules('chess', {
    ...about, except: ['github.com/acme/playground'], land: 'pull_merged', review: 'person', alone: 'nothing', look_at: ['migrations/', '*.sql'], accounts: ['claude', 'others'],
    owners_release: true, recorded: true, firm: ['release', 'review'],
  }, { computers: [computer()] });
  const card = document.querySelector('[aria-label="Rules"]')!;
  expect(words()).toContain('Set by an owner for github.com/acme/*, except github.com/acme/playground.');
  expect([...card.querySelectorAll('li')].map(wordsOf)).toEqual([
    'Changes are merged by a person in a pull request', 'Another person approves changes before they are merged', 'A person reviews changes in migrations/ or *.sql', 'No automation',
    'Only models from Claude and other providers', 'Only owners can release (no exceptions)', 'Commits record who approved the work',
  ]);
  expect(card.querySelector('input, button, textarea')).toBeNull();
  expect(document.querySelector('[aria-label="Computers"]')!.textContent).not.toContain('Bo');
});

it('are not there for an organization that has none', async () => {
  await rules('chess', {});
  expect(words()).toContain('No rules set.');
  expect(words()).not.toContain('Computers');
});
