import { expect, it, vi } from 'vitest';
import type { OtherDevices } from '../api/types';
import { useDialogStore } from '../ui/dialog';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, type Answers, type Said } from '../../tests/page';
import DevicesTab from './DevicesTab.vue';

const NETWORK = { by: 'network', address: 'http://192.168.1.20:8080', encrypted: false } as const;
const TAILSCALE = { by: 'tailscale', address: 'http://100.101.102.103:8080', encrypted: true } as const;
const PHONE = { id: 'd1', name: 'iPhone', added: '2027-01-03T10:00:00Z', seen: '2027-01-04T09:00:00Z' };

async function open<Call extends string>(first: OtherDevices, answers?: Answers<Call>) {
  const state = { is: first };
  const server = serve({
    'GET /api/devices': () => state.is,
    'POST /api/devices/code': { code: 'ABCDEFGH', until: new Date(Date.now() + 600_000).toISOString() },
    'PUT /api/devices/way': (body: { by: string; address: string }) => {
      const chosen = body.by === 'own' ? { by: 'own' as const, address: body.address, encrypted: true } : [NETWORK, TAILSCALE].find((w) => w.by === body.by)!;
      return (state.is = { ...state.is, ways: [chosen, ...state.is.ways.filter((w) => w.by !== chosen.by)] });
    },
    'DELETE /api/devices/d1': () => { state.is = { ...state.is, devices: [] }; },
  }, answers);
  await show(DevicesTab, { pinia: stores() });
  /** What the server says from now on. */
  const becomes = async (next: OtherDevices) => {
    state.is = next;
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
  };
  return { server, becomes };
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

it('shows a code for the camera and for the hand, until a device has used it', async () => {
  const { becomes } = await open({ devices: [], ways: [NETWORK, TAILSCALE] });
  expect(text()).toContain('Local network · 192.168.1.20:8080');
  expect(text()).toContain('Not encrypted: others on this network can read the traffic.');
  await press('Show code');
  expect(document.querySelector('[aria-label="QR code"]')).not.toBeNull();
  expect(text()).toContain('ABCD-EFGH');
  await becomes({ devices: [PHONE], ways: [NETWORK, TAILSCALE] });
  expect(text()).toContain('iPhone');
  expect(text()).not.toContain('ABCD-EFGH');
  expect(control('Show code')).toBeTruthy();
});

it('says that a code has ended', async () => {
  await open({ devices: [], ways: [NETWORK] }, { 'POST /api/devices/code': { code: 'ABCDEFGH', until: '2020-01-01T00:00:00Z' } });
  await press('Show code');
  expect(text()).toContain('The code has expired');
  expect(text()).not.toContain('ABCD-EFGH');
  expect(control('Show new code')).toBeTruthy();
});

it('uses another way to this computer', async () => {
  const { server } = await open({ devices: [], ways: [NETWORK, TAILSCALE] });
  await press('Connect over');
  await press(/^Tailscale/);
  expect(server.sent('PUT /api/devices/way')).toEqual([{ by: 'tailscale', address: '' }]);
  expect(text()).toContain('100.101.102.103:8080');
  expect(text()).not.toContain('Not encrypted');
});

it('takes an address that the person has set up, and keeps what was typed when it is none', async () => {
  let answer: Said<'PUT /api/devices/way'> = new Refusal(400, 'This is not the address of a server.');
  const { server } = await open({ devices: [], ways: [NETWORK] }, { 'PUT /api/devices/way': () => answer });
  await press('Connect over');
  await press(/^Custom address/);
  // No code leads to an address that is not there yet.
  expect(text()).not.toContain('Show code');
  await fill(field('Custom address'), 'board');
  await press('Save');
  expect(alerts()).toEqual(['The address was not saved. This is not the address of a server.']);
  expect((field('Custom address') as HTMLInputElement).value).toBe('board');
  answer = { devices: [], ways: [{ by: 'own', address: 'https://board.example.com', encrypted: true }, NETWORK] };
  await fill(field('Custom address'), 'https://board.example.com');
  await press('Save');
  expect(server.sent('PUT /api/devices/way').at(-1)).toEqual({ by: 'own', address: 'https://board.example.com' });
  expect(text()).toContain('board.example.com');
  expect(control('Show code')).toBeTruthy();
});

it('has the command that lets others in when the server takes only this computer', async () => {
  const command = "wallfacer run -addr :8403 -home '/srv/it is a try'";
  const { becomes } = await open({ devices: [], ways: [], command });
  const copied = vi.fn(async () => {});
  vi.stubGlobal('navigator', { clipboard: { writeText: copied } });
  expect(text()).toContain(`To connect over the network, stop Wallfacer and run${command}`);
  await press('Copy command');
  expect(copied).toHaveBeenCalledWith(command);
  expect(field('Custom address')).toBeTruthy();
  expect(text()).not.toContain('Show code');
  // An address of their own leads here without it.
  await becomes({ devices: [], ways: [{ by: 'own', address: 'https://board.example.com', encrypted: true }], command });
  expect(text()).not.toContain('stop Wallfacer');
  expect(control('Show code')).toBeTruthy();
});

it('names no command when the server takes others and the computer is in no network', async () => {
  await open({ devices: [], ways: [] });
  expect(text()).toContain('Connect overNo network address found');
  expect(text()).not.toContain('stop Wallfacer');
  expect(field('Custom address')).toBeTruthy();
});

it('removes a device once the person is sure', async () => {
  const { server } = await open({ devices: [PHONE], ways: [NETWORK] });
  const asked = vi.spyOn(useDialogStore(), 'confirm').mockResolvedValue(false);
  await press('Remove the iPhone');
  expect(server.sent('DELETE /api/devices/d1')).toEqual([]);
  asked.mockResolvedValue(true);
  await press('Remove the iPhone');
  expect(server.sent('DELETE /api/devices/d1')).toHaveLength(1);
  expect(text()).not.toContain('iPhone');
});
