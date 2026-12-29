// The pull request of a task's branch.
import { call } from '../stores/call';

export const loadPull = (id: string, signal?: AbortSignal) => call('GET /tasks/{id}/pr', { id, signal });
