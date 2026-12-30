// The dialog for a new task is a part of the board and of the page of a project. Over a task that is
// open there it opens as well, and the task stays open.
import { useRouter } from 'vue-router';
import { BOARD, projectOf } from '../lib/links';
import { useUiStore } from '../stores/ui';

export function useNewTask() {
  const ui = useUiStore();
  const router = useRouter();
  return () => {
    ui.newTask = true;
    const { path } = router.currentRoute.value;
    if (path !== BOARD && projectOf(path) === undefined) void router.push(BOARD);
  };
}
