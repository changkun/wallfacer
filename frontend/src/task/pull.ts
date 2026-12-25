// The pull request of a task's branch.
import { api } from '../api/client';

export interface TaskPull {
  number: number;
  title: string;
  state: string;
  draft?: boolean;
  html_url?: string;
}

export interface PullState {
  /** "owner/name"; empty when no folder of the task is a repository on GitHub, so that there can be none. */
  repository: string;
  pull_request: TaskPull | null;
}

export const loadPull = (taskId: string, signal?: AbortSignal) => api<PullState>('GET', `/api/tasks/${taskId}/pr`, undefined, signal);
