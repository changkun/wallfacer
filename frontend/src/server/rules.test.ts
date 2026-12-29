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
async function choose(name: string, option: string) {
  await press(name);
  await press(option, document.querySelector('[role=listbox]')!);
}

it('are written by an owner, and hold with a press', async () => {
  const sent = await rules('acme', {});
  expect(document.body.textContent).not.toContain('Save rules');
  await fill(field('Apply to'), 'github.com/acme/*\n\n  github.com/acme-labs/tool ');
  await fill(field('Except'), 'github.com/acme/playground');
  await choose('Work lands', 'With a pull request merged by a person');
  await choose('Review before landing', 'By an agent');
  await choose('Automation may', 'Start tasks');
  await fill(field('Files a person must review'), 'migrations/');
  await press('Claude');
  await press('Other providers');
  await press('Only owners can release');
  await press('Record approval in commits');
  expect(sent()).toEqual([]);
  expect(words()).toContain('Unsaved changes');
  await press('Save rules');
  expect(sent()).toEqual([{ number: 0, rules: {
    repositories: ['github.com/acme/*', 'github.com/acme-labs/tool'], except: ['github.com/acme/playground'], land: 'pull_merged', review: 'agent', alone: 'start', look_at: ['migrations/'],
    accounts: ['claude', 'others'], owners_release: true, recorded: true, firm: [], spending_hidden: false,
  } }]);
  expect(document.body.textContent).not.toContain('Save rules');
});

it('say nothing again when what was chosen is taken out', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', accounts: ['claude'], firm: ['land'] });
  await choose('Work lands', 'No rule');
  await press('Claude');
  await press('Save rules');
  expect(sent()).toEqual([{ number: 4, rules: { ...NO_RULES, ...about } }]);
});

it('have an exception, unless an owner says that there is none', async () => {
  const sent = await rules('acme', { ...about, land: 'pull', alone: 'nothing', accounts: ['claude'], recorded: true });
  expect([...document.querySelectorAll('[aria-label$=": exceptions"]')].map(wordsOf)).toEqual(['Can be bypassed with a reason']);
  await choose('Work lands: exceptions', 'No exceptions');
  await press('Save rules');
  expect(sent()[0].rules.firm).toEqual(['land']);
  await choose('Work lands: exceptions', 'Can be bypassed with a reason');
  await press('Save rules');
  expect(sent()[1].rules.firm).toEqual([]);
  // The host has the approval of another person, and the button to do without.
  await choose('Review before landing', 'By another person');
  expect(document.querySelectorAll('[aria-label$=": exceptions"]')).toHaveLength(0);
});

it('cannot ask for another person where there is no pull request to look at', async () => {
  await rules('acme', { ...about, land: 'push' });
  await press('Review before landing');
  const other = () => control(/^By another person/, document.querySelector('[role=listbox]')!);
  expect(other().getAttribute('aria-disabled')).toBe('true');
  expect(other().textContent).toContain('Requires a pull request');
  await press('By an agent', document.querySelector('[role=listbox]')!);
  await choose('Work lands', 'With a pull request');
  await choose('Review before landing', 'By another person');
  await press('Work lands');
  expect(control(/^With a direct push/, document.querySelector('[role=listbox]')!).getAttribute('aria-disabled')).toBe('true');
});

it('are kept as they were written when the server does not take them, and can be discarded', async () => {
  await rules('acme', { ...about }, { refusal: new Refusal(409, 'Somebody else has changed the rules meanwhile.', 'rules_changed') });
  await fill(field('Except'), 'github.com/acme/playground');
  await press('Save rules');
  expect(alerts().join()).toContain('Somebody else has changed the rules meanwhile.');
  expect(textIn(field('Except'))).toBe('github.com/acme/playground');
  await press('Discard');
  expect(textIn(field('Except'))).toBe('');
  expect(document.body.textContent).not.toContain('Save rules');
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
    'Work lands with a pull request merged by a person', 'Another person approves work before it lands', 'A person reviews changes in migrations/ or *.sql', 'No automation',
    'Only models from Claude and other providers', 'Only owners can release (no exceptions)', 'Commits record who accepted the work',
  ]);
  expect(card.querySelector('input, button, textarea')).toBeNull();
  expect(document.querySelector('[aria-label="Your computers"]')!.textContent).not.toContain('Bo');
});

it('are not there for an organization that has none', async () => {
  await rules('chess', {});
  expect(words()).toContain('No rules set.');
  expect(words()).not.toContain('Your computers');
});
