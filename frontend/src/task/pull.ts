// The pull request of a task's branch.
import { api } from '../api/client';
import type { TaskPullRequest } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';

export const loadPull = (taskId: string, signal?: AbortSignal) => api<TaskPullRequest>('GET', inWorkspace(`/tasks/${taskId}/pr`), undefined, signal);
