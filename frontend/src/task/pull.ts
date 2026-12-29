// The pull requests of a task's branch, one for each repository.
import { call } from '../stores/call';

export const loadPulls = (id: string, signal?: AbortSignal) => call('GET /tasks/{id}/pr', { id, signal });
