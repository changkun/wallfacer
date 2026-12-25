// The way from the list of the task prompts on Plan to the prompt itself.
import { defineStore } from 'pinia';
import { useSpecStore } from '../stores/specs';

export const useAgentStore = defineStore('agentSession', () => {
  /** Gives the prompt of a task the focus on Plan. A chat about it begins with its first message. */
  async function openPlanForTask(taskId: string, title: string, prompt: string): Promise<void> {
    if (taskId) useSpecStore().focusTask(taskId, title, prompt);
  }
  return { openPlanForTask };
});
