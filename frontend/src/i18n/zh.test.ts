// The sentences of the server as it says them, in Chinese.
import { readFileSync } from 'node:fs';
import { beforeAll, describe, expect, it } from 'vitest';
import { answers } from './zh';

let fromServer: (text: string) => string;
let page: typeof import('../inbox/said');
beforeAll(async () => {
  const i18n = await import('.');
  await i18n.speak('zh');
  ({ fromServer } = i18n);
  page = await import('../inbox/said');
});

describe('a sentence of the server with values in it', () => {
  it.each([
    // The history of a task
    ['Pushed to main of shop as commit 1a2b3c4.', '已推送到 shop 的 main，提交为 1a2b3c4。'],
    ['Synced shop with main (3 commits).', '已将 shop 与 main 同步（3 个提交）。'],
    ['Synced shop with main (1 commit).', '已将 shop 与 main 同步（1 个提交）。'],
    ['shop was not synced: the branch main no longer exists.', 'shop 没有同步：分支 main 已不存在。'],
    ['shop was not synced: main has 2 commits of its own in /code/shop, and the remote has 1 commit.', 'shop 没有同步：/code/shop 的 main 比远程多 2 个提交，远程比它多 1 个提交。'],
    ['The agent did not respond for 2 hours and was stopped.', 'Agent 有 2 小时没有响应，已被停止。'],
    ['The hook “Tell the team. Then wait” started a task.', '钩子“Tell the team. Then wait”启动了一个任务。'],
    ['`make lint` changed `a.go`, `b.go`, `c.go` and 2 more.', '`make lint` 更改了 `a.go`、`b.go`、`c.go` 以及另外 2 个。'],
    ['`npm ci` failed in shop (exit status 1). The agent is told.', '`npm ci` 在 shop 中失败（exit status 1）。已告诉 agent。'],
    ['The hook “Check it” started a task. The hook “Tell them” started a task.', '钩子“Check it”启动了一个任务。钩子“Tell them”启动了一个任务。'],
    ['The agent did not respond for 30 minutes and was stopped.', 'Agent 有 30 分钟没有响应，已被停止。'],
    ['The work still does not pass “Tester”, and the limit of returns is reached. Read its answer, then message the agent.', '更改仍然没有通过“Tester”，并且已达到退回次数的上限。请阅读它的回答，再给 agent 发消息。'],
    ['shop was not synced: the remote of /code/shop does not answer: ssh: no route to host.', 'shop 没有同步：/code/shop 的远程仓库没有响应：ssh: no route to host。'],
    ['shop was not synced: it could not be compared with origin/main: exit status 128.', 'shop 没有同步：无法与 origin/main 比较：exit status 128。'],
    // Why work was not merged
    ['main in shop cannot be updated because of your uncommitted changes in `.env`. Move them out of the folder, then select Retry.', '无法更新 shop 的 main：`.env` 中有未提交的本地更改。请先把这些文件移出文件夹，然后选择“重试”。'],
    ['main in shop was not updated because of the state of the folder.', '没有更新 shop 的 main：文件夹目前的状态不允许。'],
    ['No commit message could be generated. Write one, then select Update pull request.', '未能生成提交说明。请自己写一条，然后选择“更新 pull request”。'],
    ['`src/a.go` has changed since your review. Review it, then select Create pull request.', '`src/a.go` 在评审之后又有更改。请重新评审，然后选择“新建 pull request”。'],
    ['main in shop cannot be updated because of your uncommitted changes in `src/cart.ts`. Commit or stash them, then select Retry merge.', '无法更新 shop 的 main：`src/cart.ts` 中有未提交的本地更改。请先提交这些更改，或者用 git stash 暂存，然后选择“重试合并”。'],
    ['main in shop cannot be updated because of an unfinished rebase, merge or bisect. Finish or abort it, then select Retry.', '无法更新 shop 的 main：有未完成的变基、合并或二分查找。请先完成或中止它，然后选择“重试”。'],
    ['The work conflicts with main of shop in `a.go`, `b.go`. The agent tried 3 times.', '更改与 shop 的 main 有冲突：`a.go`、`b.go`。Agent 已尝试 3 次。'],
    ['The agent resolved a conflict in shop and says: “I kept both. Is that right?” Review the changes, then select Merge.', 'Agent 解决了 shop 中的冲突，并留言：“I kept both. Is that right?”请评审更改，然后选择“合并”。'],
    ['`make test` fails with the work on main of shop. Nothing has changed since it failed before.', '更改放到 shop 的 main 上之后，`make test` 失败。上次失败之后没有任何变化。'],
    ['The check `make test` took too long in shop and was stopped.', '检查 `make test` 在 shop 中用时太长，已被停止。'],
    ['The check `make test` took too long and was stopped.', '检查 `make test` 用时太长，已被停止。'],
    ['Tally requires pull requests, but shop is not on GitHub. An owner of Tally can exclude it from the rules.', 'Tally 要求使用 pull request，但 shop 不在 GitHub 上。Tally 的所有者可以让它不受这些规则约束。'],
    // What a chat answers
    ['The spec is drafted and can become validated or archived.', '设计文档的状态：已起草（drafted）。可以改为：已确认（validated）或已归档（archived）。'],
    ['There is no status “done”. The spec is complete and can become testing, stale or archived.', '没有“done”这种状态。设计文档的状态：已完成（complete）。可以改为：testing、已过时（stale）或已归档（archived）。'],
    ['2 tasks created. They do not wait for “Totals” and “Tax”, which are not complete and have no tasks.', '已新建 2 个任务。它们不会等待“Totals”和“Tax”，这些设计文档没有完成，也没有任务。'],
    // The file with hooks of a repository
    ['Hook 2 of “done” in wallfacer.yaml is not valid. An agent cannot work at this moment. Enter a command.', 'wallfacer.yaml 中“done”的第 2 个钩子无效。Agent 不能在这个时机工作，请输入命令。'],
  ])('%s', (said, told) => {
    expect(fromServer(said)).toBe(told);
  });

  it('is told line by line', () => {
    expect(fromServer('Git cannot update main in shop.\n\nGit cannot update main in docs.')).toBe('Git 无法更新 shop 的 main。\n\nGit 无法更新 docs 的 main。');
    expect(fromServer('No task was created.\n“Totals”: This spec is archived. Unarchive it first.')).toMatch(/^没有新建任务。\n“Totals”: \p{Script=Han}/u);
    expect(fromServer('The plan of the agent was not used:\n\n- "a" has no "do".')).toBe('Agent 的拆分方案没有采用：\n\n- "a" has no "do".');
  });

  it('keeps a name that is also a word', () => {
    expect(fromServer('Merged into testing of shop as commit 1a2b3c4.')).toBe('已合并到 shop 的 testing，提交为 1a2b3c4。');
    expect(fromServer('The hook “complete” started a task.')).toBe('钩子“complete”启动了一个任务。');
  });

  it('stays in English beside words that nobody knows', () => {
    const said = 'The agent tried 3 times. Nobody has written this down.';
    expect(fromServer(said)).toBe(said);
  });

  it('does not take long for a long text', () => {
    const said = 'The “work” of main in `shop`, and more. '.repeat(400);
    const began = performance.now();
    expect(fromServer(said)).toBe(said);
    expect(performance.now() - began).toBeLessThan(1000);
  });
});

it('knows each sentence by its own form, and by no other one', () => {
  const values = (key: string) => key.replace(/\{(\d+)\}/g, (_, n: string) => `v${n}`);
  const forms = Object.entries(answers).filter(([key]) => /\{\d+\}/.test(key) && !key.endsWith('|value'));
  expect(forms.length).toBeGreaterThan(100);
  const wrong = forms.filter(([key, text]) => fromServer(values(key)).replaceAll(' ', '') !== values(text).replaceAll(' ', ''));
  expect(wrong.map(([key]) => `${key} → ${fromServer(values(key))}`)).toEqual([]);
});

it('has all sentences with which a branch of a repository can stop work', () => {
  const file = (name: string) => readFileSync(`${import.meta.dirname}/../../../internal/runner/${name}`, 'utf8');
  const said = ['landing.go', 'landing_blocked.go', 'pull.go', 'look.go', 'commit.go', 'evidence.go'].flatMap((name) => (
    [...file(name).replace(/"\s*\+\s*"/g, '').matchAll(/forPerson\([^"]*?"([A-Z%][^"]{3,})"/g)].map(([, text]) => text!)));
  let at = 0;
  const keyOf = (text: string) => { at = 0; return text.replace(/%(?:\[\d+\])?[a-z]/g, () => `{${at++}}`); };
  expect(said.length).toBeGreaterThan(12);
  expect(said.map(keyOf).filter((key) => !(key in answers))).toEqual([]);
});

it('tells a notice and a reason of the Inbox', () => {
  expect(page.noticeText('3 events, the next at 14:00 · 2 things wait for you · 1 task merged since yesterday')).toBe('3 个日程，下一个 14:00 开始 · 2 个事项等待处理 · 昨天以来合并了 1 个任务');
  expect(page.noticeText('The work does not pass make test. Nothing has changed since it failed before. · Files')).toBe('更改没有通过 make test。上次失败之后没有任何变化。 · Files');
  expect(page.reasonIn('“add a parser” is waiting for them')).toBe('“add a parser”在等待允许');
  expect(page.reasonIn('main in shop cannot be updated because of your uncommitted changes in src/cart.ts. Commit or stash them, then select Retry merge')).not.toContain('`');
  expect(page.reasonIn('The work does not pass make test')).toBe('更改没有通过 make test');
  expect(page.titleOf({ title: 'Daily summary', path: '/schedule' })).toBe('每日摘要');
  expect(page.reasonIn('main in shop has newer commits that conflict with this work in a.go, b.go. Cancel this task, then sync main again.')).toBe('shop 的 main 有更新的提交，与这个任务的更改冲突：a.go, b.go。请取消这个任务，然后重新同步 main。');
  expect(page.reasonIn('The work does not pass make test. Nothing has changed since it failed before.')).toBe('更改没有通过 make test。上次失败之后没有任何变化。');
});

it('tells the activity of a task, and what a reviewer could not do', async () => {
  const { entriesOf } = await import('../task/open/events');
  const { problemsOf } = await import('../task/open/problems');
  const event = (id: number, event_type: 'system' | 'error', data: object) => ({ id, task_id: 't1', event_type, data, created_at: '2026-12-25T10:00:00Z' });
  expect(entriesOf([
    event(1, 'system', { result: '`make lint` changed `a.go` and `b.go`.' }),
    event(2, 'error', { error: 'The agent exited with code 1.', detail: 'npm ERR! missing script' }),
  ]).map(({ text }) => text)).toEqual(['make lint 更改了 a.go 和 b.go。', 'Agent 已退出，退出码为 1。']);
  expect(problemsOf({ outcome: 'impossible', votes: [{ model: 'one', outcome: 'impossible', says: 'The reviewer took too long and was stopped.' }] }).map(({ name }) => name)).toEqual(['评审者用时太长，已被停止。']);
});
