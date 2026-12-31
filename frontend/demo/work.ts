// What becomes of a task: an agent begins, writes what it does, and hands over; the work is
// merged; and the switches of the workspace start and merge without a person.
import type { CommentThread, HookRun, OversightPhase, Task, TaskDiff, TaskEvent, TaskUsage, TurnUsageRecord, WorkVerdict } from '../src/api/types.gen';
import { leavesOpen } from '../src/task/notes';
import { MODEL, type Part, type Step, type Work, perform, usageOf } from './agent';
import { answer } from './comments';
import { Refusal } from './refusal';
import { checked, merged, mergedBy, pushed } from './shippingState';
import { FOLDER, type World, now } from './world';

/** Who writes down what an agent does for a task in its next turn. */
export type Script = (task: Task, said: string) => Work;

type Trigger = 'user' | 'feedback' | 'auto_promote' | 'auto_submit' | 'system';

/** How long a merge takes, and the checks of the branch after it. */
const MERGE_MS = 2600;
const CHECKS_MS = 6000;

const committed = () => Array.from(crypto.getRandomValues(new Uint8Array(20)), (n) => n.toString(16).padStart(2, '0')).join('');
const inWorktree = (id: string) => `/home/me/.latere/worktrees/${id}/agentlog`;

function plus(a: TaskUsage, b: ReturnType<typeof usageOf>): TaskUsage {
  return {
    input_tokens: a.input_tokens + b.input_tokens, output_tokens: a.output_tokens + b.output_tokens, cache_read_input_tokens: a.cache_read_input_tokens + b.cache_read_tokens,
    cache_creation_input_tokens: a.cache_creation_input_tokens + b.cache_creation_tokens, cost_usd: Math.round((a.cost_usd + b.cost_usd) * 100) / 100,
  };
}

/** What a turn was about, in a few words, for the summary of the work. */
const phasesOf = (steps: Step[], turn: number): OversightPhase[] => {
  const files = [...new Set(steps.flatMap((s) => ('edit' in s ? [s.edit] : 'write' in s ? [s.write] : [])))];
  const runs = steps.filter((s) => 'run' in s).length;
  return files.length ? [{ timestamp: now(), turn, title: `Change ${files.length === 1 ? files[0] : `${files.length} files`}`, summary: `${files.map((f) => `\`${f}\``).join(', ')}.${runs ? ' The tests ran after it.' : ''}` }] : [];
};

export class Board {
  /** How to stop the agents that work, by their tasks. */
  private readonly working = new Map<string, () => void>();

  /** Agents go on when `goes` is fulfilled: while a film waits to begin, they stay at what they do. */
  constructor(private readonly world: World, private readonly script: Script, private readonly goes = Promise.resolve()) {}

  // ---- An agent works

  start(id: string, by: Trigger = 'user') {
    const task = this.world.task(id);
    if (task.status !== 'backlog') throw new Refusal(409, 'task_not_in_backlog', 'This task has already been started.');
    void this.work(task, '', by);
  }

  /** The agent goes on where it was stopped or has failed. */
  resume(id: string) {
    const task = this.world.task(id);
    if (task.status !== 'waiting' && task.status !== 'failed') throw new Refusal(409, 'task_not_waiting', 'Only a task that waits for you can be resumed.');
    void this.work(task, '', 'user');
  }

  /** The agent of a task gets a message, and goes on with its work. */
  reply(id: string, text: string, comments: CommentThread[]) {
    const task = this.world.task(id);
    const message = { id: crypto.randomUUID(), from: { kind: 'person' as const }, text, sent: now(), turn: task.turns + 1, ...(comments.length && { comments: comments.map(({ id: thread }, i) => ({ no: i + 1, thread })) }) };
    if (task.status === 'in_progress') { // it is given to the agent after the turn
      this.world.change(id, { inbox: [...task.inbox ?? [], { ...message, turn: undefined }] });
      return;
    }
    void this.world.happened(id, 'message', message);
    void this.work(task, [text, ...comments.map((thread) => thread.said.at(-1)?.text)].filter(Boolean).join('\n\n'), 'feedback');
  }

  private async work(task: Task, said: string, by: Trigger) {
    const { id } = task;
    const turn = task.turns + 1;
    const work = this.script(task, said);
    const from = task.status;
    const first = from === 'backlog';
    const started = now();
    const waited = task.inbox ?? [];
    this.world.change(id, {
      status: 'in_progress', turns: turn, failure_category: undefined, queued_at: undefined, inbox: undefined, landing: undefined, started_at: task.started_at ?? started,
      steps: [...task.steps ?? [], { agent: 'impl', name: 'Implementation', turn, started }],
      ...(first && { branch_name: `task/${id.slice(0, 8)}`, targets: { [FOLDER]: 'main' }, worktree_paths: { [FOLDER]: inWorktree(id) }, position: -1 }),
    });
    await this.deliver(id, waited, turn);
    await this.world.happened(id, 'state_change', { from, to: 'in_progress', trigger: by });
    await this.span(id, 'span_start', turn);
    const output = await this.world.outputOf(id);
    output.turn(turn);
    this.working.set(id, perform(work, {
      folder: inWorktree(id), say: (event) => output.say(event), does: (action) => this.world.does(id, action), goes: this.goes,
      done: () => { this.working.delete(id); output.end(); void this.handOver(id, work, turn, started); },
    }));
  }

  /** The messages that wait go to the agent with its turn. */
  private async deliver(id: string, messages: NonNullable<Task['inbox']>, turn: number) {
    for (const message of messages) await this.world.happened(id, 'message', { ...message, turn });
  }

  private span(id: string, what: TaskEvent['event_type'], turn: number) { return this.world.happened(id, what, { phase: 'agent_turn', label: `implementation_${turn}` }); }

  /** The turn is over, and the work waits for the person. */
  private async handOver(id: string, work: Work, turn: number, started: string) {
    const { world } = this;
    const task = world.task(id);
    const usage = usageOf(work);
    const before = await world.detail<TaskDiff>(id, 'diff');
    const diff = work.diff?.(before.diff) ?? before.diff;
    world.say(id, 'diff', { diff, behind_counts: {} } satisfies TaskDiff);
    if (diff !== before.diff) pushed(world.shipping, id);
    if (work.evidence) world.say(id, 'evidence', { requirements: work.evidence });
    const { phases = [] } = await world.detail<{ phases?: OversightPhase[] }>(id, 'oversight');
    world.say(id, 'oversight', { status: 'ready', generated_at: now(), phases: [...phases, ...phasesOf(work.steps, turn)] });
    const turns = await world.detail<TurnUsageRecord[]>(id, 'turn-usage');
    const { cache_creation_tokens, cache_read_tokens: cache_read_input_tokens, ...tokens } = usage;
    world.say(id, 'turn-usage', [...turns, { turn, timestamp: now(), ...tokens, cache_read_input_tokens, cache_creation_tokens, stop_reason: 'end_turn', sandbox: task.sandbox, sub_agent: 'implementation' }]);
    await this.span(id, 'span_end', turn);
    await world.happened(id, 'output', { result: work.answer, stop_reason: 'end_turn' });
    await world.happened(id, 'state_change', { from: 'in_progress', to: 'waiting', trigger: 'system' });
    await this.answerComments(id, work.replies ?? {});

    for (const run of task.hooks ?? []) if (run.answers) world.sayAt(`/tasks/${id}/hooks/${run.id}/verdict`, { outcome: 'passed', votes: run.answers.map(({ model = MODEL }) => ({ model, outcome: 'passed' })) } satisfies WorkVerdict);

    const waited = task.inbox ?? [];
    const given = work.evidence?.filter((r) => r.by !== 'none').length;
    world.change(id, {
      status: 'waiting', result: work.answer, stop_reason: 'end_turn', usage: plus(task.usage, usage), worked_ms: (task.worked_ms ?? 0) + Date.now() - Date.parse(started),
      usage_breakdown: { ...task.usage_breakdown, implementation: plus(task.usage_breakdown?.implementation ?? { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 }, usage) },
      steps: task.steps?.map((s) => (s.turn === turn ? { ...s, ended: now(), outcome: 'done' } : s)), hooks: task.hooks?.map((run) => passedAgain(run)),
      unchanged: !diff, evidence: work.evidence ? { shown: given, not_checked: work.evidence.length - (given ?? 0) || undefined } : task.evidence, commit_message: work.commit,
      inbox: undefined,
    });
    if (waited.length) this.reply(id, waited.map((m) => m.text).join('\n\n'), []);
    else this.automate();
  }

  private async answerComments(id: string, replies: Record<string, string>) {
    const list = await this.world.detail<{ threads: CommentThread[] }>(id, 'comments');
    answer(list.threads, replies);
    this.world.say(id, 'comments', list);
    this.world.answerComments(id);
  }

  /** A person ends the turn of an agent. */
  stop(id: string) {
    const task = this.world.task(id);
    if (task.status !== 'in_progress') throw new Refusal(409, 'task_not_running', 'No agent works on this task.');
    this.working.get(id)?.();
    this.working.delete(id);
    void this.world.outputOf(id).then((output) => output.end());
    void this.world.happened(id, 'state_change', { from: 'in_progress', to: 'waiting', trigger: 'user' });
    this.world.change(id, { status: 'waiting', failure_category: 'stopped', steps: task.steps?.map((s, i, all) => (i === all.length - 1 ? { ...s, ended: now(), outcome: 'stopped' } : s)) });
  }

  // ---- The work is merged

  merge(id: string, by: Trigger = 'user') {
    const task = this.world.task(id);
    if (task.status !== 'waiting') throw new Refusal(409, 'task_not_waiting', 'Only a task that waits for you can be merged.');
    void this.world.happened(id, 'state_change', { from: 'waiting', to: 'committing', trigger: by });
    this.world.change(id, { status: 'committing', landing: { accepted_at: now(), step: 'rebase', ...(by === 'auto_submit' && { by_automation: true }) } });
    setTimeout(() => { void this.land(id, by); }, MERGE_MS);
  }

  private async land(id: string, by: Trigger) {
    const { world } = this;
    const task = world.task(id);
    const { diff } = await world.detail<TaskDiff>(id, 'diff');
    const [commit, base] = [committed(), committed()];
    const at = now();
    const subject = task.commit_message ?? task.title ?? task.prompt.split('\n')[0];
    if (diff) {
      world.say(id, 'commits', [{ repository: FOLDER, hash: commit, subject, author: 'Changkun Ou', authored_at: at, attempt: task.execution_attempt, turn: task.turns, patch: diff }]);
      await world.happened(id, 'system', { result: `Merged into main of agentlog as commit ${commit.slice(0, 8)}.` });
    }
    await world.happened(id, 'state_change', { from: 'committing', to: 'done', trigger: by });
    // Through its pull request, if it has one, and else directly.
    const pull = task.pulls?.[FOLDER];
    const merges = [{ at, commits: { [FOLDER]: commit }, bases: { [FOLDER]: base } }];
    world.change(id, { status: 'done', landing: undefined, ...(diff && { commit_hashes: { [FOLDER]: commit }, ...(pull ? mergedBy({ merges }, FOLDER, { ...pull, merged: commit }) : { merges }) }) });
    if (diff) {
      world.shipping.coming = world.shipping.coming.filter((c) => c.task?.id !== id);
      const change = merged(world.shipping, { title: task.title ?? subject, kind: 'feat', task, pull: pull?.number, commit });
      setTimeout(() => { checked(world.shipping, change); }, CHECKS_MS);
    }
    this.automate();
  }

  // ---- Without a person

  /** Does what the switches of the workspace allow. Called whenever something has changed. */
  automate() {
    const { automation, parallel_limit: limit, workspace } = this.world.workspace;
    const tasks = this.world.tasks.filter((t) => t.kind !== 'routine');
    if (automation.autosubmit) for (const t of tasks) if (t.status === 'waiting' && !leavesOpen(t, workspace.turns_alone)) this.merge(t.id, 'auto_submit');
    if (!automation.autoimplement) return;
    const isDone = (id: string) => tasks.find((t) => t.id === id)?.status === 'done';
    const next = tasks.filter((t) => t.status === 'backlog' && !(Date.parse(t.scheduled_at ?? '') > Date.now()) && (t.depends_on ?? []).every(isDone)).sort((a, b) => a.position - b.position);
    const room = (limit || Infinity) - tasks.filter((t) => t.status === 'in_progress').length;
    for (const { id } of next.slice(0, Math.max(0, room))) this.start(id, 'auto_promote');
  }

  /** An agent has been at work since before the demo was opened. It does this while its command runs, and then comes to its end. */
  async goOn(id: string, work: Part, during: string) {
    const begins = () => {};
    this.working.set(id, begins);
    const output = await this.world.outputOf(id);
    if (this.working.get(id) !== begins) return; // somebody has stopped it
    this.working.set(id, perform(work, {
      folder: inWorktree(id), during, goes: this.goes, say: (event) => { if (event.kind !== 'system_init') output.say(event); }, does: (action) => this.world.does(id, action),
      done: () => { this.working.delete(id); void this.finish(id); },
    }));
  }

  /** Such an agent comes to its end. */
  async finish(id: string) {
    const task = this.world.task(id);
    if (task.status !== 'in_progress' || this.working.has(id)) return;
    const work = this.script(task, '');
    const output = await this.world.outputOf(id);
    const turn = task.steps?.at(-1)?.turn ?? task.turns;
    // What waits for this agent is part of what it does until its end.
    const waited = task.inbox ?? [];
    this.world.change(id, { inbox: undefined });
    await this.deliver(id, waited, turn);
    this.working.set(id, perform(work, {
      folder: inWorktree(id), say: (event) => { if (event.kind !== 'system_init') output.say(event); }, does: (action) => this.world.does(id, action),
      done: () => { this.working.delete(id); output.end(); void this.handOver(id, work, turn, task.steps?.at(-1)?.started ?? now()); },
    }));
  }
}

/** The commands and agents that check the work look again after each turn, and find nothing now. */
const passedAgain = (run: HookRun): HookRun => ({ ...run, started: now(), ended: now(), outcome: 'passed', problems: undefined, answers: run.answers?.map((a) => ({ ...a, outcome: 'passed' })) });
