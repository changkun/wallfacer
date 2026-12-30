import { nextTick, ref, watch, type Ref } from 'vue';

/**
 * Keeps what a pane shows in its place when something takes rows away below that. The browser would
 * scroll the rest down to the end of the pane. The answer is how much room, in pixels, the pane needs
 * after its last row for that, or 0 where it needs none.
 */
export function useHeldScroll(pane: Ref<HTMLElement | null>, when: () => unknown) {
  const room = ref(0);
  watch(when, async () => {
    const el = pane.value;
    if (!el) return;
    const from = el.scrollTop;
    room.value = 0;
    await nextTick();
    const now = el.scrollTop;
    if (now >= from) return;
    const top = el.getBoundingClientRect().top;
    const end = (el.lastElementChild?.getBoundingClientRect().bottom ?? top) - top + now;
    room.value = from + el.clientHeight - end;
    await nextTick();
    el.scrollTop = from;
  });
  return room;
}
