import { expect, it } from 'vitest';
import { noticeText, reasonIn, titleOf } from './said';

it('says in English what the server says', () => {
  const titles = ['main fails in tally', 'v0.5.0 of tally was not released', 'Deployment to production', 'Hooks to allow in tally', 'Merging is paused in tally', 'tally.example is down', 'v0.5.0 of tally',
    '1 thing waits for you', '3 things wait for you', '2 new errors in production', 'The daily backup failed'];
  expect(titles.map((title) => titleOf({ title, path: '/shipping' }))).toEqual(titles);
  const reasons = ['Since “Round the total”', 'Conflicts with main', 'Behind main', 'Back after the fix in v0.8.1', '1 proposal', '2 proposals', 'Local and remote main have diverged', '“deploy.sh” failed', 'Ann asked you to take it',
    'The task had 12 turns without you', 'Waiting for your review', 'GitHub issue #52', 'Linear issue ENG-1'];
  expect(reasons.map(reasonIn)).toEqual(reasons);
  const texts = ['The task failed. See why, then retry it · tally', '“lint” failed. Have the agent fix it, or accept the work · tally', 'Ann: Look at this. It is late. · tally', 'In 1 minute', 'In 10 minutes · Room 2', 'Began 5 minutes ago', 'Began at 09:00 · Room 2', 'Today, 14:00', 'Tomorrow, 14:00 · Brief ready', 'Now · Open its note', 'Brief failed. See the server log.',
    'Summary ready', 'Summary ready, 2 proposals', 'Summary failed', 'Returned 502 Bad Gateway', 'Not reachable from this computer: no response within 10 seconds', 'Ann edited the task. It does not start automatically. Read the changes · tally',
    'Task created from an error in production · tally', 'Task created from GitHub issue #52 · tally', 'Task created from Linear issue ENG-1 · tally'];
  expect(texts.map(noticeText)).toEqual(texts);
});
