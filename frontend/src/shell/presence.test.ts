import { describe, it, expect } from 'vitest';
import { settingsWith } from '../../tests/models';
import type { AgentAtWork } from '../api/types.gen';
import { derivePresence } from './presence';

const at = (over = {}) => ({ id: 't1', title: 'Greet', prompt: 'Say hello', status: 'in_progress', ...over }) as never;
const agent = (over: Partial<AgentAtWork>): AgentAtWork => ({ kind: 'task', id: 't1', started_at: '2026-07-01T10:00:00Z', ...over });
const nobody = { tasks: [], agents: [], chat: (id: string) => (id === 'c1' ? { name: 'Release plan', project: 'p1' } : { name: 'New chat', project: '' }), settings: settingsWith() };
const rows = (present: Partial<Parameters<typeof derivePresence>[0]>) => derivePresence({ ...nobody, ...present });

describe('derivePresence', () => {
  it('names the task an agent works on, what it does, and where to see it', () => {
    const r = rows({
      tasks: [
        at(), at({ id: 't2', title: '', prompt: 'Wave\nto all', sandbox: 'codex' }),
        at({ id: 't3', status: 'committing' }), at({ id: 't4', status: 'waiting' }),
        at({ id: 't5', steps: [{ name: 'Plan', outcome: 'done' }, { name: 'Implementation' }] }),
        at({ id: 't6', hooks: [{ kind: 'review' }] }),
      ],
    });
    expect(r.map((p) => [p.name, p.doing, p.model])).toEqual([
      ['Greet', undefined, 'claude'], ['Wave', undefined, 'openai'], ['Greet', 'Merging', undefined], ['Greet', 'Implementation', 'claude'], ['Greet', 'Reviewing', undefined],
    ]);
    expect(r[1].to).toEqual({ path: '/board', query: { task: 't2' } });
  });

  it('says what the agent of a task does, of several the tool that was taken up last', () => {
    const does = (since: string, tool?: string, on?: string) => agent({ activity: 'implementation', action: { tool, on, since } });
    const doing = (...agents: AgentAtWork[]) => rows({ tasks: [at()], agents }).map((p) => [p.doing, p.whole]);
    expect(doing(does('2026-07-01T10:00:01Z', 'Edit', 'web/app.js'))).toEqual([['Editing app.js', 'Editing web/app.js']]);
    expect(doing(does('2026-07-01T10:00:02Z', 'Bash', 'make'), does('2026-07-01T10:00:01Z', 'Read', 'a.go'), does('2026-07-01T10:00:03Z'))).toEqual([['Running make', 'Running make']]);
    expect(doing(agent({ activity: 'title' })), 'before anything is known').toEqual([[undefined, undefined]]);
  });

  it('names the chat in which an agent answers, whatever others do for it', () => {
    const [title, answer, commit] = (['title', 'agent-session', 'commit_message'] as const).map((activity) => agent({ kind: 'chat', id: 'c1', activity }));
    const row = expect.objectContaining({ name: 'Chat', doing: 'Answering in “Release plan”', to: { path: '/projects/p1', query: { chat: 'c1' } } });
    expect(rows({ agents: [title, answer, commit] })).toEqual([row]);
    expect(rows({ agents: [title] }).map((p) => p.doing)).toEqual(['Naming']);
  });

  it('names what else an agent works at, each thing once, with its page', () => {
    const r = rows({
      agents: [
        agent({ kind: 'note', id: 'n1', name: 'Monday', activity: 'note' }),
        agent({ kind: 'note', id: 'n1', name: 'Monday', activity: 'note' }),
        agent({ kind: 'pull', id: '12', folder: '/shop', name: 'Retry', activity: 'pull-review' }),
        agent({ kind: 'agent', id: '', activity: 'agent-draft' }),
        agent({ kind: 'account', id: 'claude' }),
        agent({ kind: 'chat', id: 'c2', activity: 'commit_message' }),
      ],
    });
    expect(r.map((p) => [p.name, p.doing, p.to])).toEqual([
      ['Monday', 'Writing', { path: '/notes/n1' }],
      ['Retry', 'Reviewing', { path: '/shipping/review', query: { folder: '/shop', number: '12' } }],
      ['New agent', 'Drafting', { path: '/settings', query: { tab: 'agents' } }],
      ['Claude', 'Testing', { path: '/settings', query: { tab: 'models' } }],
      ['Chat', 'Committing', { path: '/chat', query: { chat: 'c2' } }],
    ]);
  });

  it('names a task once while its own agent works', () => {
    const agents = [agent({ activity: 'title' }), agent({ activity: 'implementation' })];
    expect(rows({ tasks: [at()], agents }).map((p) => p.name)).toEqual(['Greet']);
  });

  it('names a task whose own agent rests, and several in one row', () => {
    const tasks = [at({ status: 'done' }), at({ id: 't2', title: 'Wave', status: 'waiting' })];
    const [one] = rows({ tasks, agents: [agent({ activity: 'oversight' })] });
    expect([one.name, one.doing, one.to]).toEqual(['Greet', 'Summarizing', { path: '/board', query: { task: 't1' } }]);
    const both = (activity: AgentAtWork['activity']) => rows({ tasks, agents: [agent({ activity: 'oversight' }), agent({ id: 't2', activity })] }).map((p) => [p.name, p.doing, p.to]);
    expect(both('oversight')).toEqual([['2 tasks', 'Summarizing', '/board']]);
    expect(both('title')).toEqual([['2 tasks', undefined, '/board']]);
  });

  it('leaves out what the cards of the board say', () => {
    const tasks = [at(), at({ id: 't2', title: '', status: 'backlog' }), at({ id: 't3', status: 'done' })];
    const agents = [agent({ activity: 'implementation' }), agent({ id: 't2', activity: 'title' }), agent({ id: 't3', activity: 'oversight' })];
    expect(rows({ tasks, agents, listed: true }).map((p) => [p.name, p.doing])).toEqual([['Greet', 'Summarizing']]);
  });
});
