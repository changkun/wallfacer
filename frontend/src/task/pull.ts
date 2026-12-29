// The pull requests of a task's branch, one for each repository.
import { ApiError } from '../api/client';
import { call } from '../stores/call';

export const loadPulls = (id: string, signal?: AbortSignal) => call('GET /tasks/{id}/pr', { id, signal });

const UNCONNECTED = new Set(['github_no_app', 'github_not_connected', 'github_connection_ended']);
/** Whether GitHub was not asked because the person has not connected it. */
export const notConnected = (e: unknown) => e instanceof ApiError && UNCONNECTED.has(e.code);
