import { beforeEach, describe, expect, it } from 'vitest';
import { Refusal, serve, stores } from '../../../tests/page';
import { commentOn, parseDiff, placeOf } from './diff';
import { messageOf, useReplyStore } from './reply';

const [a, b] = parseDiff([
  '=== api ===', 'diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -7,2 +7,2 @@', ' same', '-old', '+new `x`',
  '=== web ===', 'diff --git a/b.ts b/b.ts', '--- a/b.ts', '+++ b/b.ts', '@@ -1 +1 @@', '-1', '+2', '',
].join('\n'));

beforeEach(() => { stores(); });

describe('a reply', () => {
  it('is the text as it was written when there are no comments', () => {
    expect(messageOf({ text: ' Use port 80. ', comments: [] })).toBe('Use port 80.');
  });

  it('names file, line and code of each comment', () => {
    const replies = useReplyStore();
    replies.write('t1', 'Nearly.');
    replies.comment('t1', commentOn(b, b.lines[2], 'Why 2?'));
    replies.comment('t1', commentOn(a, a.lines[3], 'Rename it'));
    replies.comment('t1', commentOn(a, a.lines[2], 'Keep this'));
    replies.comment('t1', commentOn(a, a.lines[1], '  '));
    expect(messageOf(replies.of('t1'))).toBe([
      'Nearly.', '## Comments on the changes', '### web: b.ts', 'Line 1, `2`:\nWhy 2?',
      '### api: a.go', 'Line 8, `` new `x` ``:\nRename it', 'Line 8 (removed), `old`:\nKeep this',
    ].join('\n\n'));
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
    const server = serve({ 'POST /tasks/t1/feedback': {} });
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
    serve({ 'POST /tasks/t1/feedback': () => { replies.write('t1', 'First and more'); } });
    await replies.send('t1');
    expect(replies.of('t1').text).toBe('First and more');
  });
});
