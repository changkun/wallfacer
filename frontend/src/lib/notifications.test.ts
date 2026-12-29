import { afterEach, beforeEach, expect, test, vi } from 'vitest';

beforeEach(() => { vi.resetModules(); });
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('an answer that is given in another tab, or in the browser, counts here at once', async () => {
  const browser = { permission: 'default' };
  vi.stubGlobal('Notification', browser);
  const status = { onchange: () => {} } as unknown as PermissionStatus;
  vi.spyOn(navigator.permissions, 'query').mockResolvedValue(status);
  const { mayNotify, notificationsRefused } = await import('./notifications');
  await Promise.resolve();
  expect(mayNotify.value).toBe(false);
  browser.permission = 'granted';
  status.onchange!(new Event('change'));
  expect(mayNotify.value).toBe(true);
  browser.permission = 'denied';
  status.onchange!(new Event('change'));
  expect([mayNotify.value, notificationsRefused.value]).toEqual([false, true]);
});

test('a browser that does not say when the answer changes is asked for it', async () => {
  const browser = { permission: 'default' };
  vi.stubGlobal('Notification', browser);
  vi.spyOn(navigator.permissions, 'query').mockRejectedValue(new TypeError('notifications is not a permission'));
  const { mayNotify, readPermission } = await import('./notifications');
  browser.permission = 'granted';
  readPermission();
  expect(mayNotify.value).toBe(true);
});
