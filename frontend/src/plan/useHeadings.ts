// The headings of a rendered text, and which of them is being read.
import { nextTick, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue';

export interface Heading {
  id: string;
  text: string;
  /** From 0 on, for the highest level that the text uses. */
  depth: number;
}

/** What is above this line of the window counts as read. */
const READING_LINE = 150;

export function useHeadings(root: Ref<HTMLElement | null>, content: () => string) {
  const headings = ref<Heading[]>([]);
  const current = ref('');
  let elements: HTMLElement[] = [];

  function collect() {
    elements = [...root.value?.querySelectorAll<HTMLElement>('h1, h2, h3') ?? []].filter((el) => el.textContent?.trim());
    const level = (el: HTMLElement) => Number(el.tagName[1]);
    const top = Math.min(...elements.map(level));
    headings.value = elements.map((el, i) => ({ id: String(i), text: el.textContent!.trim(), depth: level(el) - top }));
    follow();
  }
  function follow() {
    const passed = elements.filter((el) => el.getBoundingClientRect().top <= READING_LINE).length;
    current.value = String(Math.max(0, passed - 1));
  }
  watch(content, async () => { await nextTick(); collect(); });
  // Of the pane, which is somewhere above the text.
  onMounted(() => { collect(); document.addEventListener('scroll', follow, { capture: true, passive: true }); });
  onBeforeUnmount(() => document.removeEventListener('scroll', follow, { capture: true }));

  function go(id: string) {
    const smooth = !window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    elements[Number(id)]?.scrollIntoView({ behavior: smooth ? 'smooth' : 'auto', block: 'start' });
  }
  return { headings, current, go };
}
