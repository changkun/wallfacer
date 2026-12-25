import type { Message, Task } from '../src/api/types';

/** A task as the server sends it: what is empty is left out. */
export function aTask(over: Partial<Task> = {}): Task {
  const at = new Date().toISOString();
  return {
    schema_version: 1, id: 't1', title: 'Task', prompt: '', status: 'backlog',
    session_id: null, result: null, stop_reason: null, turns: 0, timeout: 60, position: 0,
    usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 },
    created_at: at, updated_at: at, ...over,
  };
}

/** A message that the agent has not read; one with a turn was given to it. */
export const toTask = (id: string, text: string, over: Partial<Message> = {}): Message => (
  { id, text, from: { kind: 'person' }, sent: new Date().toISOString(), ...over });
