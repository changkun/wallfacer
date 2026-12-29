import { beforeEach, describe, expect, it } from 'vitest';
import { aThread, commentsOnTask } from '../../../tests/comments';
import { Refusal, serve, stores } from '../../../tests/page';
import { useThreadStore } from '../../comments/threads';
import { commentOn, parseDiff, placeOf } from './diff';
import { useReplyStore } from './reply';

const [a, b] = parseDiff([
  '=== api ===', 'diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -7,2 +7,2 @@', ' same', '-old', '+new `x`',
  '=== web ===', 'diff --git a/b.ts b/b.ts', '--- a/b.ts', '+++ b/b.ts', '@@ -1 +1 @@', '-1', '+2', '',
].join('\n'));

const ACCEPTED = { status: 'ok' };

beforeEach(() => { stores(); });

describe('a reply', () => {
  it('hands the comments to the server first, and sends all that the agent does not have', async () => {
    const replies = useReplyStore();
    const server = serve({ ...commentsOnTask([aThread('c1', 'open'), aThread('c2', 'given')]), 'POST /tasks/t1/feedback': ACCEPTED });
    await useThreadStore().load('/tasks/t1');
    replies.write('t1', ' Nearly. ');
    replies.comment('t1', commentOn(b, b.lines[2], 'Why 2?'));
    replies.comment('t1', commentOn(a, a.lines[2], ' Keep this '));
    replies.comment('t1', commentOn(a, a.lines[1], '  '));
    await replies.send('t1');
    expect(server.sent('POST /tasks/t1/comments')).toEqual([
      { folder: 'web', path: 'b.ts', removed: false, from: 1, to: 1, lines: '2', text: 'Why 2?' },
      { folder: 'api', path: 'a.go', removed: true, from: 8, to: 8, lines: 'old', text: 'Keep this' },
    ]);
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Nearly.', comments: ['c1', 'c3', 'c4'] }]);
    expect(replies.of('t1')).toMatchObject({ text: '', comments: [] });
  });

  it('keeps the comments that the server did not take', async () => {
    const replies = useReplyStore();
    const server = serve({ 'POST /tasks/t1/comments': new Refusal(500, 'The comment could not be saved.'), 'POST /tasks/t1/feedback': ACCEPTED });
    replies.comment('t1', commentOn(b, b.lines[2], 'Why 2?'));
    await expect(replies.send('t1')).rejects.toThrow('The comment could not be saved.');
    expect(replies.written('t1').map((c) => c.text)).toEqual(['Why 2?']);
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
  });

  it('keeps one comment for each line, and tells a removed line from the new one beside it', () => {
    const replies = useReplyStore();
    replies.comment('t1', commentOn(a, a.lines[2], 'one'));
    replies.comment('t1', commentOn(a, a.lines[2], 'one more'));
    replies.comment('t1', commentOn(a, a.lines[3], 'two'));
    expect(replies.of('t1').comments.map((c) => c.text)).toEqual(['one more', 'two']);
    replies.remove('t1', placeOf(a, a.lines[2]));
    expect(replies.of('t1').comments.map((c) => c.text)).toEqual(['two']);
  });

  it('is still there after the page has been loaded again, and gone once it was sent', async () => {
    useReplyStore().write('t1', 'Half a sentence');
    stores();
    const server = serve({ 'POST /tasks/t1/feedback': ACCEPTED });
    expect(useReplyStore().of('t1').text).toBe('Half a sentence');
    await useReplyStore().send('t1');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Half a sentence' }]);
    expect(useReplyStore().of('t1').text).toBe('');
    stores();
    expect(useReplyStore().of('t1').text).toBe('');
  });

  it('is kept when it could not be sent, and when more was written meanwhile', async () => {
    const replies = useReplyStore();
    replies.write('t1', 'First');
    serve({ 'POST /tasks/t1/feedback': new Refusal(400, 'The task does not wait.') });
    await expect(replies.send('t1')).rejects.toThrow('The task does not wait.');
    expect(replies.of('t1').text).toBe('First');
    serve({ 'POST /tasks/t1/feedback': () => { replies.write('t1', 'First and more'); return ACCEPTED; } });
    await replies.send('t1');
    expect(replies.of('t1').text).toBe('First and more');
  });
});
