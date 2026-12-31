import { expect, it, vi } from 'vitest';
import { settingsOf } from './settings';

const { transformIndexHtml } = settingsOf('http://localhost:8080');

it('the page of the dev server has the key of the server that it talks to', async () => {
  const asked = vi.spyOn(globalThis, 'fetch')
    .mockResolvedValue(new Response('<head><script>window.__WALLFACER__={"serverApiKey":"k;1","version":"v1"};</script></head>'));
  expect(await transformIndexHtml()).toEqual([{ tag: 'script', children: 'window.__WALLFACER__={"serverApiKey":"k;1","version":"v1"};' }]);
  expect(asked).toHaveBeenCalledWith('http://localhost:8080');
});

it('says so when another program answers there', async () => {
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('<title>Something else</title>'));
  await expect(transformIndexHtml()).rejects.toThrow('http://localhost:8080 is no Wallfacer.');
});
