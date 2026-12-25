// The pull request of a task's branch.
import { api } from '../api/client';
import type { TaskPullRequest } from '../api/types.gen';

export const loadPull = (taskId: string, signal?: AbortSignal) => api<TaskPullRequest>('GET', `/api/tasks/${taskId}/pr`, undefined, signal);
