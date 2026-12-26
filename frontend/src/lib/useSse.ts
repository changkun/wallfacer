// The events of the server: a text of blocks, each with a name and JSON data.
import { onScopeDispose, toValue, watch, type MaybeRefOrGetter } from 'vue';
import { follow } from './live';

export interface Events {
  /** What to do with the data of an event, by its name. One without a name is a "message". */
  listeners: Record<string, (data: unknown) => void>;
  /** The server has begun to look, the first time and each time after a loss. */
  onOpen?: () => void;
  /** The server does not give this stream. It is asked again after a while. */
  onRefused?: (status: number) => void;
}

const FIRST_RETRY_MS = 1000;
const LONGEST_RETRY_MS = 30_000;

/** Takes the text in pieces and gives the events in it. */
function eventReader(onEvent: (name: string, data: string) => void) {
  let rest = '';
  return (text: string) => {
    // The first half of an end may have been the last character.
    let from = Math.max(rest.length - 1, 0);
    rest += text;
    for (let end = rest.indexOf('\n\n', from); end >= 0; end = rest.indexOf('\n\n', from)) {
      let name = 'message';
      const data: string[] = [];
      for (const line of rest.slice(0, end).split('\n')) {
        if (line.startsWith('event: ')) name = line.slice(7);
        else if (line.startsWith('data: ')) data.push(line.slice(6));
      }
      rest = rest.slice(end + 2);
      from = 0;
      if (data.length) onEvent(name, data.join('\n'));
    }
  };
}

/** Listens to the events at url until the function it returns is called. */
export function openEvents(url: string, { listeners, onOpen, onRefused }: Events): () => void {
  let retryMs = FIRST_RETRY_MS;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let stop = () => {};

  function begin() {
    stop = follow(url, {
      onStart: (status) => { if (status === 200) onOpen?.(); else onRefused?.(status); },
      onText: eventReader((name, data) => {
        retryMs = FIRST_RETRY_MS;
        listeners[name]?.(JSON.parse(data));
      }),
      // The server does so when it refuses, and when a page takes too long.
      onEnd: () => {
        retry = setTimeout(begin, retryMs);
        retryMs = Math.min(retryMs * 2, LONGEST_RETRY_MS);
      },
      onLost: begin,
    });
  }

  begin();
  return () => {
    clearTimeout(retry);
    stop();
  };
}

/**
 * Listens for as long as the caller is there and the page is in sight: for most
 * streams the server looks at files every few seconds, and that for each page.
 * One that a page needs out of sight too is opened with always. It moves when the
 * address does, and there is none while the address is empty. What it returns asks at
 * once, where the next try would come later.
 */
export function useSse({ url, always, ...events }: Events & { url: MaybeRefOrGetter<string>; always?: boolean }) {
  let close: (() => void) | undefined;
  function stop() {
    close?.();
    close = undefined;
  }
  function look() {
    const at = toValue(url);
    if (at && (always || document.visibilityState !== 'hidden')) close ??= openEvents(at, events);
    else stop();
  }
  // At once, so that no event of the old address is taken for one of the new.
  watch(() => toValue(url), () => { stop(); look(); }, { immediate: true, flush: 'sync' });
  document.addEventListener('visibilitychange', look);
  onScopeDispose(() => {
    document.removeEventListener('visibilitychange', look);
    stop();
  });
  return { retry: () => { stop(); look(); } };
}
