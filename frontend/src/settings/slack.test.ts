import { expect, it } from 'vitest';
import type { SlackConnection } from '../api/types';
import { alerts, control, field, fill, press, Refusal, serve, show, stores, type Answers } from '../../tests/page';
import SlackCard from './SlackCard.vue';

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
  await show(SlackCard, { pinia: stores() });
  return server;
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

it('leads to an app that may only post, and connects with its address', async () => {
  const server = await open(NOWHERE);
  const made = new URL(control(/Make the app in Slack/).getAttribute('href')!);
  expect(made.origin + made.pathname).toBe('https://api.slack.com/apps');
  const app = JSON.parse(made.searchParams.get('manifest_json')!);
  expect(app.oauth_config.scopes).toEqual({ bot: ['incoming-webhook'] });
  // Slack takes no longer ones.
  expect(app.display_information.name.length).toBeLessThanOrEqual(35);
  expect(app.display_information.description.length).toBeLessThanOrEqual(140);

  expect((control('Connect') as HTMLButtonElement).disabled).toBe(true);
  expect((field('Webhook address') as HTMLInputElement).type).toBe('password');
  await fill(field('Webhook address'), ` ${ADDRESS} `);
  await press('Connect');
  expect(server.sent('PUT /api/slack')).toEqual([{ address: ADDRESS }]);
  expect(text()).toContain('Connected');
  expect(document.querySelector('input')).toBeNull();
});

it('keeps what was typed when Slack does not take it', async () => {
  await open(NOWHERE, { 'PUT /api/slack': new Refusal(422, 'Slack does not know this address.') });
  await fill(field('Webhook address'), ADDRESS);
  await press('Connect');
  expect(alerts()).toEqual(['Slack is not connected. Slack does not know this address.']);
  expect((field('Webhook address') as HTMLInputElement).value).toBe(ADDRESS);
});

it('disconnects, and leads to where the app can be deleted', async () => {
  await open(THERE);
  await press('Disconnect');
  expect(text()).toContain('Not connected');
  expect(control('Delete the app in Slack').getAttribute('href')).toBe('https://api.slack.com/apps');
});

it('asks for another address when the one of before has ended', async () => {
  await open({ connected: true, ended: true });
  expect(text()).toContain('Slack no longer takes messages at this address');
  await fill(field('Webhook address'), ADDRESS);
  await press('Connect');
  expect(text()).not.toContain('no longer takes');
  expect(text()).toContain('Connected');
});

it('does not say "not connected" when the connection could not be read', async () => {
  await open(new Refusal(500, 'The keyring is locked.'));
  expect(alerts()[0]).toContain('The connection to Slack could not be read. The keyring is locked.');
  expect(text()).not.toMatch(/not connected/i);
});
