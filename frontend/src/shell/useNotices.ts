// What the person should know now, such as that a meeting begins: as a message in
// the page and, while they look at something else, as a notification of the browser.
import { useRouter } from 'vue-router';
import type { Notice } from '../api/types';
import { mayNotify } from '../lib/notifications';
import { useSse } from '../lib/useSse';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useToastStore } from '../ui/toast';

/** Long enough for somebody who comes back to the page. */
const STAYS_MS = 5 * 60_000;

export function useNotices() {
  const router = useRouter();
  const toasts = useToastStore();
  const workspaces = useWorkspacesStore();
  // The addresses of the console do not say in which workspace they are.
  const opening = useAction(async (path: string, workspace?: string) => {
    if (workspace && !workspaces.isActive(workspace)) await workspaces.activate(workspace);
    await router.push(path);
  }, { failed: 'The page was not opened.' });

  function tell({ id, title, text, path, workspace, call }: Notice) {
    const open = () => { if (path) void opening.run(path, workspace); };
    const looksHere = document.visibilityState === 'visible' && document.hasFocus();
    // Somebody who looks at the page on which it is has seen it happen.
    if (looksHere && path && workspace && workspaces.isActive(workspace) && router.resolve(path).path === router.currentRoute.value.path) return;
    if (mayNotify.value && !looksHere) {
      // Each tab of the console shows it. With one tag they are one notification.
      const shown = new Notification(title, { body: text, tag: id, icon: '/static/wallfacer-icon.png' });
      shown.onclick = () => { window.focus(); open(); shown.close(); };
    }
    const words = text ? `${title}: ${text}` : title;
    if (call) toasts.pushWithAction(words, 'Join', () => { window.open(call, '_blank', 'noopener'); }, { timeout: STAYS_MS });
    else if (path) toasts.pushWithAction(words, 'Open', open, { timeout: STAYS_MS });
    else toasts.push(words, { timeout: STAYS_MS });
  }

  // The computer shows it by itself when no page says that it can.
  useSse({ url: () => `/api/notices/stream?shows=${mayNotify.value}`, always: true, listeners: { notice: (data) => tell(data as Notice) } });
}
