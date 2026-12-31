// Begins a chat: one that belongs to no project on a page of its own, and one of a project on the page of that.
// Nothing is made before the first message, and what was begun in the last new chat is still in the field.
import { useRouter } from 'vue-router';
import { newChatLink } from '../projects/openChat';
import { FIRST } from '../projects/projects';
import { useUiStore } from '../stores/ui';

export function useNewChat() {
  const ui = useUiStore();
  const router = useRouter();
  return (project = FIRST) => {
    ui.newChat = project;
    return router.push(newChatLink(project));
  };
}
