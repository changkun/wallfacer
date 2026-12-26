// What a program of a preview prints, while it is on the page.
import { onScopeDispose, ref, watch } from 'vue';
import { followText } from '../lib/followText';
import { reason } from '../ui/action';

/** As much as the server keeps; see internal/preview. */
const KEPT = 256 * 1024;
/** How often the page follows it. */
const FOLLOW_MS = 100;

/** Follows the output at path. key changes when the program begins anew at the same path. */
export function useOutput(path: () => string, key: () => unknown) {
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
        all = (all + more).slice(-KEPT);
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
