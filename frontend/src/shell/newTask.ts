// The dialog for a new task is a part of the board. Over a task that is open there it opens as well,
// and the task stays open.
import { useRouter } from 'vue-router';
import { BOARD } from '../lib/links';
import { useUiStore } from '../stores/ui';

export function useNewTask() {
  const ui = useUiStore();
  const router = useRouter();
  return () => {
    ui.newTask = true;
    if (router.currentRoute.value.path !== BOARD) void router.push(BOARD);
  };
}
