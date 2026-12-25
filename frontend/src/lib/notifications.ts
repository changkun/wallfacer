// The notifications of the browser: whether they may be shown, which the person is
// asked once, when they first want to be told of something.
import { readonly, ref } from 'vue';

const there = () => typeof Notification !== 'undefined';
const granted = ref(there() && Notification.permission === 'granted');

export const mayNotify = readonly(granted);

/** Asks, unless the person has answered before. To be called from a press: browsers ignore it otherwise. */
export async function askToNotify() {
  if (!there()) return;
  if (Notification.permission === 'default') await Notification.requestPermission();
  granted.value = Notification.permission === 'granted';
}

/** Whether the person has said no, which only they can change, in the browser. */
export const notificationsRefused = () => there() && Notification.permission === 'denied';
