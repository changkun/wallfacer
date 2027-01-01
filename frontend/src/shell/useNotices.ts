// What the person should know now, such as that a meeting begins: as a message in the page and,
// while they look at something else, as a notification of the browser. What waits for them has
// its number in the navigation, and no message in the page.
import { watch } from 'vue';
import { useRouter } from 'vue-router';
import type { Notice } from '../api/types';
import { noticeText, titleOf } from '../inbox/said';
import { useToldStore } from '../inbox/told';
import { askToNotify, mayAskToNotify, mayNotify, notify } from '../lib/notifications';
import { useSse } from '../lib/useSse';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useToastStore } from '../ui/toast';
import { looksHere, useOtherTabs } from './otherTabs';
import { useBeingHere } from './useBeingHere';
import { t } from '../i18n';

/** Long enough for somebody who comes back to the page. */
const STAYS_MS = 5 * 60_000;

/** The server writes in English. The pop-up and the notification say what the list in the Inbox says. */
const translated = (notice: Notice): Notice => ({ ...notice, title: titleOf(notice), text: notice.text && noticeText(notice.text) });

export function useNotices() {
  const router = useRouter();
  const toasts = useToastStore();
  const workspaces = useWorkspacesStore();
  const told = useToldStore();
  const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
  const here = useBeingHere();

  /** What was told while nobody looked at this tab, by the ID of the notice. */
  const unseen = new Map<string, { toast?: number; shown: Notification | null }>();
  const tabs = useOtherTabs({
    onLook() {
      if (!unseen.size) return;
      for (const { shown } of unseen.values()) shown?.close();
      tabs.seen([...unseen.keys()]);
      unseen.clear();
    },
    onSeen(ids) {
      for (const id of ids) {
        const told = unseen.get(id);
        if (!told) continue;
        if (told.toast !== undefined) toasts.dismiss(told.toast);
        told.shown?.close();
        unseen.delete(id);
      }
    },
  });

  /** Whether this page shows what the notice is about, and nothing else over it. */
  function isOpen({ path, workspace }: Notice) {
    if (!path || !workspace || !workspaces.isActive(workspace)) return false;
    const there = router.resolve(path);
    const now = router.currentRoute.value;
    return there.path === now.path && [...Object.keys(there.query), 'task'].every((key) => !now.query[key] || now.query[key] === there.query[key]);
  }

  const open = ({ path, workspace }: Notice) => { if (path) void opening.run(path, workspace); };

  /** Shows a message in the page, and answers which. */
  function popUp(notice: Notice): number {
    const { title, text, path, call } = notice;
    const stays = { text, timeout: STAYS_MS };
    if (call) return toasts.pushWithAction(title, t('Join'), () => { window.open(call, '_blank', 'noopener'); }, stays);
    return path ? toasts.pushWithAction(title, t('Open'), () => { open(notice); }, stays) : toasts.push(title, stays);
  }

  async function tell(notice: Notice) {
    const { id, title, text, waits } = notice;
    here.ask();
    told.tell();
    if (looksHere() ? isOpen(notice) : await tabs.lookedAt()) return;
    const toast = waits ? undefined : popUp(notice);
    if (!looksHere()) {
      const shown = notify(id, title, text);
      if (shown) shown.onclick = () => { window.focus(); if (toast !== undefined) toasts.dismiss(toast); shown.close(); open(notice); };
      unseen.set(id, { toast, shown });
    }
    if (toast !== undefined) offer();
  }

  // Whoever is told of something in the page may want to be told outside of it.
  const asking = useAction(askToNotify, { failed: t('The browser did not ask for permission.') });
  let offered: number | undefined;
  function offer() {
    if (offered === undefined && mayAskToNotify.value) offered = toasts.pushWithAction(t('Get notifications in this browser?'), t('Allow'), () => { void asking.run(); }, { timeout: STAYS_MS });
  }
  watch(mayAskToNotify, () => { if (offered !== undefined) toasts.dismiss(offered); });

  // The computer shows it by itself, where it can, when no page says that it does.
  useSse({ url: () => `/api/notices/stream?shows=${mayNotify.value}`, always: true, listeners: { notice: (data) => { void tell(translated(data as Notice)); } } });
}
