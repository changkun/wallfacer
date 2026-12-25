// The notifications of the browser: whether they may be shown, which the person is
// asked once, when they first want to be told of something.
import { computed, ref } from 'vue';

const answer = ref<NotificationPermission | 'none'>('none');

/** Reads the answer again. They can change it in the browser, which does not say so. */
export function readPermission() {
  answer.value = typeof Notification === 'undefined' ? 'none' : Notification.permission;
}
readPermission();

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
