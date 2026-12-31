// What a place of the console is called wherever something leads to it or names it: the project that
// it is the page of, the chat, or else the page as nav.ts has it.
import type { RouteLocation } from 'vue-router';
import { useChatStore } from '../chat/chats';
import { t } from '../i18n';
import { CHAT, projectOf } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import { pageOf } from './nav';

export function usePlaceName() {
  const projects = useProjectsStore();
  const chats = useChatStore();
  return (at: Pick<RouteLocation, 'path' | 'query'>): string | undefined => {
    if (at.path === CHAT) return at.query.view === 'history' ? t('Chats') : typeof at.query.chat === 'string' ? chats.nameOf(at.query.chat) : t('Chat');
    const project = projectOf(at.path);
    return project === undefined ? pageOf(at)?.label : projects.find(project)?.name;
  };
}
