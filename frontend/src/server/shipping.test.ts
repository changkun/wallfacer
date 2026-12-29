// How the members of an organization merge and release: an owner suggests it, and the others read it.
import { expect, it } from 'vitest';
import type { OrganizationShipping } from '../api/types';
import { alerts, field, fill, press, Refusal, textIn } from '../../tests/page';
import { open, words } from '../../tests/server';

const byPull = { land: 'pull' as const, check: 'make check', release: 'none' as const, command: '' };

/** Ada owns Acme, and is a member of the chess club. */
async function shipping(org: 'acme' | 'chess', first: OrganizationShipping['shipping'], refused = false) {
  let kept = first;
  const server = await open(`/o/${org}?tab=shipping`, {
    'GET /api/o/{org}/shipping': () => ({ shipping: kept }),
    'PUT /api/o/{org}/shipping': (body: OrganizationShipping) => {
      if (refused) return new Refusal(422, 'The command for a release needs {version} where the version goes.', 'shipping_command_without_version');
      kept = body.shipping;
      return null;
    },
  });
  return () => server.sent(`PUT /api/o/${org}/shipping`);
}

it('is suggested by an owner with a press, and not while it is written', async () => {
  const sent = await shipping('acme', null);
  expect(words()).toContain('Not suggested');
  await press(/^Check/);
  await fill(field('Command that has to pass before a merge'), 'make check');
  expect(sent()).toEqual([]);
  await press('Suggest it');
  expect(sent()).toEqual([{ shipping: byPull }]);
  expect(document.querySelector('.card-foot')!.textContent).toBe('Suggested to membersStop suggesting it');

  await fill(field('Command that has to pass before a merge'), 'make test');
  expect(words()).toContain('Changed, not suggested yet');
  await press('Stop suggesting it');
  expect(sent().at(-1)).toEqual({ shipping: null });
  // What was written is not lost with it.
  expect(textIn(field('Command that has to pass before a merge'))).toBe('make test');
  await press('Suggest it');
  expect(sent().at(-1)).toEqual({ shipping: { ...byPull, check: 'make test' } });
});

it('says why a suggestion was not taken, and keeps what was written', async () => {
  await shipping('acme', byPull, true);
  await press(/^Check/);
  await fill(field('Command that has to pass before a merge'), 'make test');
  await press('Suggest it');
  expect(alerts().join()).toContain('The command for a release needs {version} where the version goes.');
  expect(textIn(field('Command that has to pass before a merge'))).toBe('make test');
  expect(words()).toContain('Changed, not suggested yet');
});

it('is read by a member, who cannot change it', async () => {
  await shipping('chess', byPull);
  expect([...document.querySelectorAll('.flow__value')].map((v) => v.textContent)).toEqual(['make check', 'Pull request', 'Not from here']);
  expect(document.querySelector('.card input, .card button')).toBeNull();
});

it('says that nobody has suggested anything', async () => {
  await shipping('chess', null);
  expect(words()).toContain('Chess club suggests no setup.');
});
