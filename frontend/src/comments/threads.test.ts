import { expect, it } from 'vitest';
import { aThread } from '../../tests/comments';
import { openWorkspace, Refusal, serve, settle, stores } from '../../tests/page';
import { useThreadStore } from './threads';

it('says of the workspace that was asked about that its comments could not be loaded, and not of the one opened since', async () => {
  stores();
  let refuse = (_: Refusal) => {};
  serve({ 'GET /comments': () => new Promise((answer) => { refuse = answer; }) });
  const threads = useThreadStore();
  const loading = threads.load('');
  await settle();

  openWorkspace('two');
  refuse(new Refusal(500, 'The comments cannot be read.'));
  await loading;
  expect(threads.failed('')).toBe('');

  openWorkspace('one');
  expect(threads.failed('')).toBe('The comments cannot be read.');
  serve({ 'GET /comments': { threads: [aThread('c1', 'open')] } });
  await threads.load('');
  expect(threads.failed('')).toBe('');
  expect(threads.of('').map((t) => t.id)).toEqual(['c1']);
});
