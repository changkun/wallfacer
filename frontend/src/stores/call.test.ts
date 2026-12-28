import { describe, expect, it, vi } from 'vitest';
import { openWorkspace, serve, stores } from '../../tests/page';
import { call } from './call';
import { here } from './openWorkspace';

describe('call', () => {
  it('asks in the open workspace, with the parts of the address and the query', async () => {
    stores();
    openWorkspace('one');
    const server = serve({ 'GET /agent/sessions/a%2Fb': { id: 'a/b' }, 'PATCH /agent/sessions/a%2Fb': { id: 'a/b' }, 'GET /tasks': [], 'GET ': null });
    await call('PATCH /agent/sessions/{id}', { id: 'a/b', body: { name: 'Tests', state: '' } });
    expect(server.sent('PATCH /agent/sessions/a%2Fb')).toEqual([{ name: 'Tests', state: '' }]);
    expect(await call('GET /tasks', { query: { q: 'a b', page: 2, archived: true, after: undefined } })).toEqual([]);
    expect(server.calls.at(-1)).toMatchObject({ call: 'GET /tasks', query: { q: 'a b', page: '2', archived: 'true' }, body: undefined });
    expect(server.calls.at(-1)?.query).not.toHaveProperty('after');
  });

  it('goes on with a workspace when another one is opened', async () => {
    stores();
    openWorkspace('one');
    const within = here();
    openWorkspace('two');
    const asked = vi.fn(async (..._: [string]) => Response.json([]));
    vi.stubGlobal('fetch', asked);
    await call('GET /tasks', { within });
    await call('GET /tasks');
    expect(asked.mock.calls.map(([address]) => address)).toEqual(['/api/o/local/w/one/tasks', '/api/o/local/w/two/tasks']);
  });

  it('asks outside of any workspace for an address of the server', async () => {
    stores();
    serve({ 'GET /api/agents/tester': { slug: 'tester' } });
    expect((await call('GET /api/agents/{slug}', { slug: 'tester' })).slug).toBe('tester');
  });

  it('ends the request with its signal', async () => {
    stores();
    const stop = new AbortController();
    let ends: AbortSignal | null | undefined;
    vi.stubGlobal('fetch', async (_: string, init: RequestInit) => { ends = init.signal; return Response.json({}); });
    await call('GET /api/slack', { signal: stop.signal });
    expect(ends).toBe(stop.signal);
  });

  // Nothing here runs: the compiler of the tests is what checks it.
  it('knows what a route takes and gives', () => {
    const wrong = () => [
      // @ts-expect-error there is no such route
      call('GET /task'),
      // @ts-expect-error the id is missing
      call('GET /tasks/{id}'),
      // @ts-expect-error a body is needed
      call('PUT /automation'),
      // @ts-expect-error a switch is no text
      call('PUT /automation', { body: { autotest: 'on' } }),
      // @ts-expect-error this route reads no body
      call('POST /tasks/{id}/stop', { id: 'a', body: {} }),
      // @ts-expect-error the switches are no state of a workspace, which v0.8.0 took them for
      call('PUT /automation', { body: { autotest: true } }).then((now) => now.workspace),
    ];
    expect(wrong).toBeTypeOf('function');
  });
});
