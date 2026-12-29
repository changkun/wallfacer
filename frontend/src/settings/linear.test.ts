import { expect, it } from 'vitest';
import type { LinearConnection } from '../api/types';
import { alerts, control, field, fill, press, Refusal, serve, show, stores, type Answers } from '../../tests/page';
import LinearTab from './LinearTab.vue';

const NOBODY: LinearConnection = { connected: false, name: '', ended: false };
const MARA = { connected: true, name: 'Mara Lind', ended: false };

async function open<Call extends string>(first: LinearConnection | Refusal, answers?: Answers<Call>) {
  const linear = { is: first };
  const server = serve({
    'GET /api/linear': () => linear.is,
    'PUT /api/linear': () => (linear.is = MARA),
    'DELETE /api/linear': () => { linear.is = NOBODY; },
  }, answers);
  await show(LinearTab, { pinia: stores() });
  return server;
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

it('connects with a key, and then says whose it is', async () => {
  const server = await open(NOBODY);
  expect(control(/Make a key in Linear/).getAttribute('href')).toBe('https://linear.app/settings/account/security');
  expect((control('Connect') as HTMLButtonElement).disabled).toBe(true);
  expect((field('Personal key') as HTMLInputElement).type).toBe('password');
  await fill(field('Personal key'), ' lin_api_1 ');
  await press('Connect');
  expect(server.sent('PUT /api/linear')).toEqual([{ key: 'lin_api_1' }]);
  expect(text()).toContain('Mara Lind');
  expect(document.querySelector('input')).toBeNull();
});

it('keeps what was typed when Linear does not accept it', async () => {
  await open(NOBODY, { 'PUT /api/linear': new Refusal(400, 'Linear does not accept this key.') });
  await fill(field('Personal key'), 'lin_api_1');
  await press('Connect');
  expect(alerts()).toEqual(['Linear is not connected. Linear does not accept this key.']);
  expect((field('Personal key') as HTMLInputElement).value).toBe('lin_api_1');
});

it('disconnects, and leads to where the key can be deleted', async () => {
  await open(MARA);
  await press('Disconnect');
  expect(text()).not.toContain('Mara Lind');
  expect(control('Delete the key in Linear').getAttribute('href')).toBe('https://linear.app/settings/account/security');
});

it('asks for another key when the one of before has ended', async () => {
  await open({ ...MARA, ended: true });
  expect(text()).toContain('Linear no longer accepts this key');
  await fill(field('Personal key'), 'lin_api_2');
  await press('Connect');
  expect(text()).not.toContain('no longer accepts');
  expect(text()).toContain('Mara Lind');
});

it('does not say "not connected" when the connection could not be read', async () => {
  await open(new Refusal(500, 'The keyring is locked.'));
  expect(alerts()[0]).toContain('The connection to Linear could not be read. The keyring is locked.');
  expect(text()).not.toMatch(/not connected/i);
});
