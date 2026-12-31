// Turns the story of a task (see tasks.mjs) into the files that the server
// keeps of it: its record, its events, what the agents printed, what they cost,
// the summary of what they did and, once it is done, its commits. Everything
// comes from the one story, so that no two screens disagree about it.
import { randomUUID } from 'node:crypto';
import { copyFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { REPOSITORY } from '../ids.mjs';
import { later } from './clock.mjs';
import { git } from './workspace.mjs';

export const MODEL = { claude: 'claude-opus-5-6', codex: 'gpt-5-codex' };

const json = (file, value) => writeFileSync(file, JSON.stringify(value, null, 2));
const lines = (file, all) => writeFileSync(file, all.map((l) => `${JSON.stringify(l)}\n`).join(''));

/** The tokens that go with a cost, in about the proportions of a real run. */
export const usageOf = (cost) => ({
  input_tokens: Math.round(cost * 900), output_tokens: Math.round(cost * 7_100),
  cache_read_input_tokens: Math.round(cost * 260_000), cache_creation_input_tokens: Math.round(cost * 22_000), cost_usd: cost,
});
const add = (a, b) => Object.fromEntries(Object.keys(b).map((k) => [k, Math.round(((a?.[k] ?? 0) + b[k]) * 1e6) / 1e6]));

const TOOL = { read: 'Read', search: 'Grep', run: 'Bash', edit: 'Edit', write: 'Write' };
const inputOf = ([kind, what, detail, to], dir) => ({
  read: { file_path: join(dir, what) },
  search: { pattern: what, path: join(dir, detail ?? '') },
  run: { command: what, description: detail },
  edit: { file_path: join(dir, what), old_string: detail, new_string: to },
  write: { file_path: join(dir, what), content: detail },
})[kind];

/** What a tool answers when the story does not say it. */
const ANSWERED = { read: 'package oauth\n', search: 'internal/oauth/client.go:42\ninternal/oauth/client.go:88', run: 'ok', edit: 'The file has been updated.', write: 'The file has been created.' };

/** What Claude Code prints during a turn. A step is a kind and its parts; `prints` and `fails` are what the tool before it answered. */
export function claudeOutput({ steps, answer, cost }, session, dir) {
  const said = (content) => ({ type: 'assistant', message: { model: MODEL.claude, content: [content] }, session_id: session });
  const out = [{ type: 'system', subtype: 'init', session_id: session, model: MODEL.claude }];
  let id;
  for (const [kind, ...parts] of steps) {
    if (kind === 'say') out.push(said({ type: 'text', text: parts[0] }));
    else if (kind === 'think') {
      out.push({ type: 'system', subtype: 'thinking_tokens', estimated_tokens: parts[1], session_id: session });
      out.push(said({ type: 'thinking', thinking: parts[0] }));
    } else if (kind === 'fails' || kind === 'prints') out[out.length - 1].message.content = [{ type: 'tool_result', tool_use_id: id, is_error: kind === 'fails', content: parts[0] }];
    else {
      id = `toolu_${String(out.length).padStart(4, '0')}`;
      out.push(said({ type: 'tool_use', id, name: TOOL[kind], input: inputOf([kind, ...parts], dir) }));
      out.push({ type: 'user', message: { content: [{ type: 'tool_result', tool_use_id: id, content: ANSWERED[kind] }] }, session_id: session });
    }
  }
  const { cost_usd: total_cost_usd, ...usage } = usageOf(cost);
  return [...out, said({ type: 'text', text: answer }), { type: 'result', subtype: 'success', is_error: false, result: answer, session_id: session, stop_reason: 'end_turn', total_cost_usd, usage }];
}

/** What the server keeps of a turn: each step with its time, spread over the minutes of the turn. */
function eventsOf({ steps, answer, cost, minutes }, session, dir, from) {
  const pause = (minutes * 60_000) / (2 * steps.length + 2);
  let at = from.getTime();
  const events = [{ kind: 'system_init', session_id: session, model: MODEL.claude, at }];
  const later = (event, part = 1) => { at += Math.round(pause * part); events.push({ ...event, at }); };
  for (const [kind, ...parts] of steps) {
    if (kind === 'say') later({ kind: 'assistant', text: parts[0] });
    else if (kind === 'think') {
      later({ kind: 'thinking', tokens: parts[1] }, 0.2);
      later({ kind: 'thinking', text: parts[0] }, 0.1);
    } else if (kind === 'fails') events.at(-1).tool = { id: events.at(-1).tool.id, error: parts[0] };
    else if (kind === 'prints') events.at(-1).tool.output = parts[0];
    else {
      const id = `toolu_${String(events.length).padStart(4, '0')}`;
      later({ kind: 'tool_start', tool: { id, name: TOOL[kind], input: inputOf([kind, ...parts], dir) } }, 0.4);
      later({ kind: 'tool_end', tool: { id, output: ANSWERED[kind] } }, kind === 'run' ? 1.4 : 0.02);
    }
  }
  later({ kind: 'assistant', text: answer });
  const { cache_read_input_tokens, ...usage } = usageOf(cost);
  later({ kind: 'result', text: answer, session_id: session, stop_reason: 'end_turn', usage: { ...usage, cache_read_input_tokens, thinking_tokens: Math.round(usage.output_tokens * 0.4) } }, 0.05);
  return events;
}

/** What Codex prints: it does everything with commands. */
function codexOutput({ steps, answer, cost }, session) {
  const command = { read: (f) => `sed -n '1,200p' ${f}`, search: (p, d) => `rg '${p}' ${d ?? ''}`.trim(), run: (c) => c };
  const items = steps.flatMap(([kind, what, detail]) => {
    if (kind === 'say') return [{ type: 'agent_message', text: what }];
    if (kind === 'edit' || kind === 'write') return [{ type: 'file_change', path: what, status: 'completed' }];
    if (kind === 'fails' || kind === 'prints' || kind === 'think') return [];
    return [{ type: 'command_execution', command: command[kind](what, detail), aggregated_output: '', exit_code: 0, status: 'completed' }];
  });
  const { cost_usd: total_cost_usd, ...usage } = usageOf(cost);
  return [
    { type: 'thread.started', thread_id: session }, { type: 'turn.started' },
    ...[...items, { type: 'agent_message', text: answer }].map((item, i) => ({ type: 'item.completed', item: { id: `item_${i}`, ...item } })),
    { type: 'result', subtype: 'success', is_error: false, result: answer, session_id: session, stop_reason: 'end_turn', total_cost_usd, usage },
  ];
}

/** A phase begins with what the agent has done or written, as the server has it from the record. After all of it are the answer and the result. */
const phasesOf = (turn, n, events) => turn.phases.map(([title, summary], i) => {
  const begins = events.slice(0, -2).filter((e) => e.kind === 'tool_start' || e.kind === 'assistant').map((e) => e.at);
  return { timestamp: new Date(begins[Math.floor((i * begins.length) / turn.phases.length)]), turn: n, title, summary };
});

/**
 * Writes one task below `store`. `made` has what git knows of it: the commit
 * that it became, or its working copy.
 */
export function writeTask(story, { store, workspace, copies, commit, copy }) {
  const dir = join(store, story.id);
  for (const d of ['traces', 'outputs']) mkdirSync(join(dir, d), { recursive: true });
  const { harness = 'claude', turns = [], status } = story;

  const events = [];
  const spent = [];
  const breakdown = {};
  let now = story.at;
  const wait = (seconds) => { now = later(now, seconds); };
  const event = (event_type, data) => events.push({ id: events.length + 1, task_id: story.id, event_type, data, created_at: now });
  const move = (from, to, trigger) => event('state_change', { from, to, trigger });
  const span = (phase, label, seconds, inside = () => {}) => {
    event('span_start', { phase, label });
    const end = later(now, seconds);
    inside();
    now = end;
    event('span_end', { phase, label });
  };
  const spend = (turn, sub_agent, cost, sandbox = harness) => {
    const usage = usageOf(cost);
    const { cache_creation_input_tokens: cache_creation_tokens, cost_usd, ...rest } = usage;
    spent.push({ turn, timestamp: now, ...rest, cache_creation_tokens, cost_usd, ...(sub_agent !== 'review' && { stop_reason: 'end_turn', sandbox }), sub_agent });
    breakdown[sub_agent] = add(breakdown[sub_agent], usage);
  };

  const task = {
    execution_attempt: 1, id: story.id, title: story.title, prompt: story.prompt, ...(story.criteria && { criteria: story.criteria }), status,
    session_id: turns.length ? `${story.id.slice(0, 8)}-5d1c-4e0b-9a41-6f2d7c3b8e90` : null, result: null, stop_reason: null, turns: turns.length,
    worked_ms: turns.reduce((sum, t) => sum + (t.beside ? 0 : t.minutes * 60_000), 0),
    ...story.fields,
    ...(story.tags && { tags: story.tags }), flow_id: story.workflow ?? 'implement', sandbox: harness,
    position: story.position ?? -1, created_at: story.at, updated_at: story.at,
    auto_retry_budget: { container_crash: 2, sync_error: 2, worktree_setup: 1 },
  };

  if (story.files) {
    mkdirSync(join(dir, 'files'));
    task.files = Object.entries(story.files).map(([name, content], i) => {
      writeFileSync(join(dir, 'files', name), content);
      return { id: `${story.id.slice(0, -1)}${i}`, name, size: Buffer.byteLength(content), type: 'text/csv' };
    });
  }

  if (story.evidence) {
    mkdirSync(join(dir, 'evidence'));
    json(join(dir, 'evidence', 'evidence.json'), story.evidence);
    for (const { file } of story.evidence.filter((e) => e.file)) copyFileSync(new URL(`./evidence/${file}`, import.meta.url), join(dir, 'evidence', file));
    const open = story.evidence.filter((e) => e.by === 'none').length;
    task.evidence = { shown: story.evidence.length - open, ...(open && { not_checked: open }) };
  }

  if (turns.length) {
    move('', story.routine ? 'in_progress' : 'backlog', story.routine ? 'system' : 'user');
    span('container_run', 'title', 3, () => { spend(1, 'title', 0.002); });
    wait(story.after ?? 40);
    task.started_at = now;
    task.environment = { model_name: MODEL[harness], api_base_url: '', sandbox: harness, recorded_at: now };
    if (!story.routine) move('backlog', 'in_progress', 'user');
    span('worktree_setup', 'worktree_setup', 0.4);
  }
  /** The files of a turn: what its agent has printed, and the steps in it. */
  const record = (turn, n, from) => {
    const place = copy?.path ?? join(copies, story.id, workspace.split('/').at(-1));
    const file = join(dir, 'outputs', `turn-${String(n).padStart(4, '0')}`);
    lines(`${file}.json`, harness === 'codex' ? codexOutput(turn, task.session_id) : claudeOutput(turn, task.session_id, place));
    const steps = eventsOf(turn, task.session_id, place, from);
    lines(`${file}.events.jsonl`, steps);
    return steps;
  };
  const oversight = { phases: [] };
  const tested = { phases: [] };
  turns.forEach((turn, i) => {
    const n = i + 1;
    const test = turn.kind === 'test';
    if (turn.reply) {
      event('message', { id: randomUUID(), from: { kind: 'person' }, text: turn.reply, sent: now, turn: n });
      move('waiting', 'in_progress', 'feedback');
      event('span_end', { phase: 'feedback_waiting', label: 'feedback_waiting' });
    } else if (test && !story.workflow) {
      move('waiting', 'in_progress', 'user');
      event('span_end', { phase: 'feedback_waiting', label: 'feedback_waiting' });
      event('system', { result: 'Test verification started', test_prompt: 'Run the program and try the change.' });
    }
    const reached = now;
    if (turn.beside) wait(-60 * turns[i - 1].minutes);
    span('board_context', `board_context_${n}`, 0.05);
    const from = now;
    const label = story.workflow ? `agent_turn_${n}` : `${test ? 'test' : 'implementation'}_${n}`;
    span('agent_turn', label, turn.minutes * 60, () => span('container_run', test ? 'testing' : 'implementation', turn.minutes * 60));
    if (turn.agent) (task.steps ??= []).push({ agent: turn.agent[0], name: turn.agent[1], turn: n, started: from, ended: now, outcome: turn.agent[2] });
    spend(n, test ? 'test' : 'implementation', turn.cost);
    if (now < reached) now = reached;
    event('output', { result: turn.answer, session_id: task.session_id, stop_reason: 'end_turn' });
    const steps = record(turn, n, from);
    if (turn.phases) (test ? tested : oversight).phases.push(...phasesOf(turn, n, steps));
    // The answer of a test stands beside the result, unless a workflow has made it.
    if (!test || story.workflow) task.result = turn.answer;
    task.stop_reason = 'end_turn';
    if (story.workflow && n < turns.length) return;
    if (status === 'failed' && n === turns.length) return;
    span('container_run', test ? 'oversight-test' : 'oversight', 6, () => spend(n, test ? 'oversight-test' : 'oversight', 0.01));
    move('in_progress', 'waiting', 'system');
    event('span_start', { phase: 'feedback_waiting', label: 'feedback_waiting' });
    wait((turn.pause ?? 2) * 60);
  });

  if (story.failure) {
    task.failure_category = story.failure.category;
    task.result = story.failure.text;
    event('error', { error: story.failure.text });
    move('in_progress', 'failed', 'system');
  }
  if (story.hooks) task.hooks = writeHooks(story.hooks, dir, workspace, turns.length, now);
  if (story.review) {
    move('waiting', 'in_progress', 'user');
    event('span_end', { phase: 'feedback_waiting', label: 'feedback_waiting' });
    const { minutes, votes } = story.review;
    const started = now;
    votes.forEach((vote, i) => {
      now = started;
      const n = ++task.turns;
      record({ answer: answerOf(vote), steps: [['run', 'git diff main', 'Read the changes']] }, n, now);
      span('agent_turn', `agent_turn_${n}`, (minutes - i) * 60, () => span('container_run', 'review', (minutes - i) * 60));
      spend(n, 'review', vote.cost);
      (task.steps ??= []).push({ agent: 'hook-review', name: 'Review', turn: n, started, ended: now, outcome: 'done' });
    });
    now = later(started, minutes * 60);
    (task.hooks ??= []).push(writeReview(story.review, dir, turns.length, started, now));
    move('in_progress', 'waiting', 'system');
    event('span_start', { phase: 'feedback_waiting', label: 'feedback_waiting' });
    wait(120);
  }

  if (status === 'done') {
    const name = workspace.split('/').at(-1);
    event('span_end', { phase: 'feedback_waiting', label: 'feedback_waiting' });
    move('waiting', 'committing', 'user');
    // The names and the order of the server. It takes each step also when there is nothing to commit.
    span('commit', 'commit', commit ? 9 : 1.4, () => { if (commit) span('container_run', 'commit_message', 7, () => spend(turns.length, 'commit_message', 0.004)); });
    span('commit', 'base', 0.3);
    span('commit', 'rebase', commit ? 0.2 : 0.014);
    span('commit', 'publish', 0.001);
    span('commit', 'here', commit ? 0.1 : 0.014);
    if (commit) {
      event('system', { result: `Merged into main of ${name} as commit ${commit.hash.slice(0, 8)}.` });
      task.commit_message = commit.subject;
      task.commit_hashes = { [workspace]: commit.hash };
      task.base_commit_hashes = { [workspace]: commit.parent };
      json(join(dir, 'commit-history.json'), [{
        repository: workspace, hash: commit.hash, subject: commit.subject, author: 'Ada', authored_at: commit.at, attempt: 1, turn: turns.length,
        patch: git(workspace, ['diff', commit.parent, commit.hash]),
      }]);
    }
    span('commit', 'cleanup', 0.2, () => span('worktree_cleanup', 'worktree_cleanup', 0.1));
    move('committing', 'done', 'user');
  }
  if (story.pull) task.pulls = { [workspace]: { id: `PR_${story.pull}`, number: story.pull, url: `${REPOSITORY}/pull/${story.pull}`, ...(commit && { merged: commit.hash }) } };
  if (turns.length) {
    task.branch_name = copy?.branch ?? `task/${story.id.slice(0, 8)}`;
    task.worktree_paths = { [workspace]: copy?.path ?? join(copies, story.id, workspace.split('/').at(-1)) };
    task.usage = Object.values(breakdown).reduce(add, undefined);
    task.usage_breakdown = breakdown;
    task.updated_at = now;
    lines(join(dir, 'turn-usage.jsonl'), spent);
    if (oversight.phases.length) json(join(dir, 'oversight.json'), { status: 'ready', generated_at: now, ...oversight });
    if (tested.phases.length) json(join(dir, 'oversight-test.json'), { status: 'ready', generated_at: now, ...tested });
  } else {
    task.usage = usageOf(0);
    move('', 'backlog', 'user');
  }
  if (status === 'done') {
    const worked = turns.reduce((sum, t) => sum + t.minutes * 60, 0) + 20;
    json(join(dir, 'summary.json'), {
      task_id: story.id, title: story.title, status, completed_at: now, created_at: story.at, duration_seconds: (now - story.at) / 1000, execution_duration_seconds: worked,
      total_turns: turns.length, total_cost_usd: task.usage.cost_usd, by_activity: breakdown, phase_count: oversight.phases.length,
    });
  }
  if (story.deleted) json(join(dir, 'tombstone.json'), story.deleted);
  if (story.archived) task.archived = true;
  json(join(dir, 'task.json'), task);
  events.forEach((e, i) => json(join(dir, 'traces', `${String(i + 1).padStart(4, '0')}.json`), e));
  return task;
}

/** What the workspace has run on the work, one after the other until now, with the file of each. */
function writeHooks(hooks, dir, workspace, turn, now) {
  mkdirSync(join(dir, 'hooks'));
  return hooks.map(({ name, outcome, prints, answers }, i) => {
    const id = randomUUID();
    writeFileSync(join(dir, 'hooks', `${id}.log`), prints ?? answers);
    const at = (n) => later(now, (n - hooks.length) * 20);
    return {
      id, name, kind: answers ? 'instruction' : 'command', moment: 'done', of: `demo-${i}`, folder: answers ? '' : workspace, trees: {},
      ...(answers && { answers: [{ turn, model: MODEL.claude, outcome }] }), started: at(i), ended: at(i + 1), outcome,
    };
  });
}

/** What a reviewer has answered, for its turn. */
const answerOf = ({ requirements = [], faults = [], says }) => [
  ...requirements.filter((r) => !r.met).map((r) => `- ${r.says} ${r.why}`), ...faults.map((f) => `- \`${f.file}:${f.line}\` ${f.says}`), says,
].filter(Boolean).join('\n') || 'I found nothing against the change.';

/** The review of the work, whose reviewers have the turns after the others, with the file of what they have found. */
function writeReview({ method, outcome, problems, votes }, dir, turns, started, ended) {
  const id = randomUUID();
  mkdirSync(join(dir, 'hooks'), { recursive: true });
  votes.forEach((vote, i) => writeFileSync(join(dir, 'hooks', i ? `${id}-${i}.log` : `${id}.log`), answerOf(vote)));
  json(join(dir, 'hooks', `${id}.json`), { outcome, votes: votes.map(({ cost: _, ...vote }) => vote) });
  return {
    id, name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, method, problems,
    answers: votes.map((vote, i) => ({ turn: turns + i + 1, model: vote.model, outcome: vote.outcome })), started, ended, outcome,
  };
}
