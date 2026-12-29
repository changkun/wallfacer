import { expect, it } from 'vitest';
import type { SlackConnection } from '../api/types';
import { alerts, control, field, fill, press, Refusal, serve, show, stores, type Answers } from '../../tests/page';
import SlackRow from './SlackRow.vue';

const NOWHERE: SlackConnection = { connected: false, ended: false };
const THERE: SlackConnection = { connected: true, ended: false };
const ADDRESS = 'https://hooks.slack.com/services/T0/B0/x';

async function open<Call extends string>(first: SlackConnection | Refusal, answers?: Answers<Call>) {
  const slack = { is: first };
  const server = serve({
    'GET /api/slack': () => slack.is,
    'PUT /api/slack': () => (slack.is = THERE),
    'DELETE /api/slack': () => { slack.is = NOWHERE; },
  }, answers);
  await show(SlackRow, { pinia: stores() });
  return server;
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

it('leads to an app that may only post, and connects with its address', async () => {
  const server = await open(NOWHERE);
  expect(document.querySelector('form')).toBeNull();
  await press('Slack');
  const made = new URL(control(/Create app/).getAttribute('href')!);
  expect(made.origin + made.pathname).toBe('https://api.slack.com/apps');
  const app = JSON.parse(made.searchParams.get('manifest_json')!);
  expect(app.oauth_config.scopes).toEqual({ bot: ['incoming-webhook'] });
  // Slack takes no longer ones.
  expect(app.display_information.name.length).toBeLessThanOrEqual(35);
  expect(app.display_information.description.length).toBeLessThanOrEqual(140);

  expect((control('Connect Slack') as HTMLButtonElement).disabled).toBe(true);
  expect((field('Webhook URL') as HTMLInputElement).type).toBe('password');
  await fill(field('Webhook URL'), ` ${ADDRESS} `);
  await press('Connect Slack');
  expect(server.sent('PUT /api/slack')).toEqual([{ address: ADDRESS }]);
  expect(text()).toContain('Connected');
  expect(document.querySelector('input')).toBeNull();
});

it('keeps what was typed when Slack does not take it', async () => {
  await open(NOWHERE, { 'PUT /api/slack': new Refusal(422, 'Slack does not know this address.') });
  await press('Slack');
  await fill(field('Webhook URL'), ADDRESS);
  await press('Connect Slack');
  expect(alerts()).toEqual(['Slack was not connected. Slack does not know this address.']);
  expect((field('Webhook URL') as HTMLInputElement).value).toBe(ADDRESS);
});

it('disconnects, and leads to where the app can be deleted', async () => {
  await open(THERE);
  await press('Slack');
  await press('Disconnect Slack');
  expect(text()).not.toContain('Connected');
  expect(control(/Delete app/).getAttribute('href')).toBe('https://api.slack.com/apps');
});

it('asks for another address when the one of before has ended', async () => {
  await open({ connected: true, ended: true });
  expect(text()).toContain('Expired');
  await press('Slack');
  await fill(field('Webhook URL'), ADDRESS);
  await press('Connect Slack');
  expect(text()).not.toContain('Expired');
  expect(text()).toContain('Connected');
});

it('does not say "not connected" when the connection could not be read', async () => {
  await open(new Refusal(500, 'The keyring is locked.'));
  expect(text()).toContain('Not loaded');
  expect(text()).not.toMatch(/not connected/i);
  await press('Slack');
  expect(alerts()[0]).toContain('The Slack connection could not be loaded. The keyring is locked.');
});
