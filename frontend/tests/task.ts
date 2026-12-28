import type { Message, Task, TaskEvent, TaskEventsPage } from '../src/api/types';

/** A task as the server sends it: what is empty is left out. */
export function aTask(over: Partial<Task> = {}): Task {
  const at = new Date().toISOString();
  return {
    execution_attempt: 1, id: 't1', title: 'Task', prompt: '', status: 'backlog',
    session_id: null, result: null, stop_reason: null, turns: 0, position: 0,
    usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 },
    created_at: at, updated_at: at, ...over,
  };
}

/** Accepted work that waits in these pull requests, by folder. */
export const onGitHub = (...numbers: number[]): Partial<Task> => ({
  status: 'waiting', landing: { accepted_at: new Date().toISOString(), on_host: true },
  pulls: Object.fromEntries(numbers.map((number) => [`/srv/${number}`, { id: `P${number}`, number, url: `https://github.example/${number}` }])),
});

/** A message that the agent has not read; one with a turn was given to it. */
export const toTask = (id: string, text: string, over: Partial<Message> = {}): Message => (
  { id, text, from: { kind: 'person' }, sent: new Date().toISOString(), ...over });

/** Answers a request for the history of a task: the entries after the one that it names. */
export const historyOf = (events: TaskEvent[], page = 1000) => (_: unknown, url: URL): TaskEventsPage => {
  const left = events.filter((e) => e.id > Number(url.searchParams.get('after')));
  const some = left.slice(0, page);
  return { events: some, next_after: some.at(-1)?.id ?? 0, has_more: left.length > page, total_filtered: events.length };
};
