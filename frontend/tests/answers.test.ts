// The stand-in for the server says what the server says. What the compiler has to refuse is
// marked as an error it expects, so that one that it lets through is an error itself.
import { beforeEach, describe, expect, it } from 'vitest';
import { call } from '../src/stores/call';
import { openWorkspace, Refusal, serve, stores } from './page';
import { aTask } from './task';

const EVENTS = { events: [], next_after: 0, has_more: false, total_filtered: 0 };

beforeEach(() => {
  stores();
  openWorkspace('one');
});

it('is not compiled when it has another form than that of its route', () => {
  // @ts-expect-error a field that the server does not have
  serve({ 'GET /tasks': [{ id: 'a', heading: 'Greet' }] });
  // @ts-expect-error a state that no task has
  serve({ 'GET /tasks': [{ id: 'a', status: 'asleep' }] });
  // @ts-expect-error nothing in place of a list
  serve({ 'GET /tasks': null });
  // @ts-expect-error nothing in place of a list, from a function
  serve({ 'GET /tasks': () => null });
  // @ts-expect-error nothing in place of a list, later
  serve({ 'GET /tasks': async () => null });
  // @ts-expect-error nothing in place of a list, inside of an answer
  serve({ 'GET /tasks/{id}/events': { ...EVENTS, events: null } });
  // @ts-expect-error the same at an address that names the task
  serve({ 'GET /tasks/a/events': { ...EVENTS, events: null } });
  // @ts-expect-error the same in a workspace that is not open
  serve({ 'GET /api/o/local/w/two/tasks/a/events': { ...EVENTS, events: null } });
  // @ts-expect-error the same in place of the usual answer
  serve({ 'GET /tasks/a/events': EVENTS }, { 'GET /tasks/a/events': { ...EVENTS, events: null } });
  // @ts-expect-error the same from then on
  serve({}).answers({ 'GET /tasks/a/events': { ...EVENTS, events: null } });
  // @ts-expect-error JSON from a route that gives a file
  serve({ 'GET /whiteboards/a': { elements: [] } });
  // @ts-expect-error an address that no route has
  serve({ 'GET /tasks/a/happenings': EVENTS });
  // @ts-expect-error an address that a route has for another method
  serve({ 'DELETE /tasks/a/events': null });
  // @ts-expect-error a call that cannot have been made
  serve({}).sent('POST /tasks/a/happenings');
});

describe('an answer', () => {
  it('may be a part, a refusal, a broken one on purpose, and come from a function or later', async () => {
    const server = serve({
      'GET /tasks/{id}': { id: 'a' },
      'GET /tasks/{id}/events': new Refusal(500, 'The disk is gone.'),
      'GET /tasks/{id}/commits': Response.json(null),
      'GET /tasks/{id}/spans': async () => ({ spans: [] }),
      'POST /tasks/{id}/seen': () => {},
      'GET /whiteboards/{id}': new Response('{}'),
    });
    expect(await call('GET /tasks/{id}', { id: 'a' })).toEqual({ id: 'a' });
    await expect(call('GET /tasks/{id}/events', { id: 'a' })).rejects.toThrow('The disk is gone.');
    expect(await call('GET /tasks/{id}/commits', { id: 'a' })).toBeNull();
    expect(await call('GET /tasks/{id}/spans', { id: 'a' })).toEqual({ spans: [] });
    expect(await call('POST /tasks/{id}/seen', { id: 'a' })).toBeNull();
    expect(server.sent('POST /tasks/a/seen')).toEqual([undefined]);
  });

  it('for one task goes before that for any', async () => {
    serve({ 'GET /tasks/{id}': aTask({ id: 'any' }), 'GET /tasks/a': aTask({ id: 'a' }) });
    expect((await call('GET /tasks/{id}', { id: 'a' })).id).toBe('a');
    expect((await call('GET /tasks/{id}', { id: 'b' })).id).toBe('any');
    // The part in braces is one part of an address, and does not take in what follows it.
    await expect(call('GET /tasks/{id}/events', { id: 'b' })).rejects.toThrow('no answer for GET /tasks/b/events');
  });

  it('for the address of a workspace holds whether that one is open or not', async () => {
    serve({ 'GET /api/o/local/w/one/tasks': [aTask({ id: 'a' })] });
    expect(await call('GET /tasks')).toHaveLength(1);
    openWorkspace('two');
    await expect(call('GET /tasks')).rejects.toThrow('no answer');
    expect(await call('GET /tasks', { within: '/api/o/local/w/one' })).toHaveLength(1);
  });

  it('changes with what a test says from then on', async () => {
    const server = serve({ 'GET /tasks': [] });
    server.answers({ 'GET /tasks': [aTask()] });
    expect(await call('GET /tasks')).toHaveLength(1);
  });
});
