// The notifications of the browser: whether they may be shown, which the person is
// asked once, and showing one.
import { computed, ref } from 'vue';
import { t } from '../i18n';

const answer = ref<NotificationPermission | 'none'>('none');
/** Chrome on a phone has the class, and refuses to make one from a page. */
let refusesPages = false;

/** Reads the answer again. Not every browser says when it has changed. */
export function readPermission() {
  answer.value = refusesPages || typeof Notification === 'undefined' ? 'none' : Notification.permission;
}
readPermission();

/** Reads it each time the person answers in another tab, or changes it in the browser. */
async function followPermission() {
  try {
    const status = await navigator.permissions.query({ name: 'notifications' });
    status.onchange = readPermission;
  } catch {
    // This browser does not say so. The answer is read when somebody asks for it.
  }
}
void followPermission();

export const mayNotify = computed(() => answer.value === 'granted');
/** Whether the person has said no, which only they can change, in the browser. */
export const notificationsRefused = computed(() => answer.value === 'denied');
/** Whether they can still be asked. */
export const mayAskToNotify = computed(() => answer.value === 'default');

/** Asks, unless the person has answered before. To be called from a press: browsers ignore it otherwise. */
export async function askToNotify() {
  readPermission();
  if (mayAskToNotify.value) await Notification.requestPermission();
  readPermission();
}

/** Where the person takes back that they have refused, in this browser. */
export function howToAllow(): string {
  const safari = /^((?!chrom|android).)*safari/i.test(navigator.userAgent);
  return safari ? t('Allow this site in Safari › Settings › Websites › Notifications') : t('Click the icon beside the address to allow notifications');
}

/**
 * Shows a notification, or returns null where the browser shows none. Those with one id
 * are one, whichever tab they are from.
 */
export function notify(id: string, title: string, text?: string): Notification | null {
  if (!mayNotify.value) return null;
  try {
    return new Notification(title, { body: text, tag: id, icon: '/static/app-icon.png' });
  } catch {
    refusesPages = true;
    readPermission();
    return null;
  }
}
