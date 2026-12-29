// Text that the server sends as a program or an agent writes it, while it is on the page.
import { onScopeDispose, ref, watch } from 'vue';
import { followText } from '../lib/followText';
import { reason } from './action';

/** How often the page follows it. */
const FOLLOW_MS = 100;

/**
 * Follows the text at path. key changes when it begins anew at the same path. What is before the
 * last `most` characters goes.
 */
export function useFollowedText(path: () => string, key: () => unknown, most: number) {
  const text = ref('');
  const error = ref('');
  let unfollow = () => {};
  let follow: ReturnType<typeof setTimeout> | undefined;

  function stop() {
    unfollow();
    clearTimeout(follow);
    follow = undefined;
  }
  function start() {
    stop();
    let all = '';
    const show = () => { follow = undefined; text.value = all; };
    unfollow = followText(path(), {
      onText: (more) => {
        all = (all + more).slice(-most);
        follow ??= setTimeout(show, FOLLOW_MS);
      },
      onEnd: () => { clearTimeout(follow); show(); error.value = ''; },
      onRefused: (why) => { clearTimeout(follow); error.value = reason(why); },
      onLost: start,
    });
  }
  watch([path, key], () => { text.value = ''; error.value = ''; start(); }, { immediate: true });
  onScopeDispose(stop);
  return { text, error };
}
