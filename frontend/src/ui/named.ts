// The chips of the tasks and specs that a text names, see lib/named.ts. What is known of them and
// how they look is no matter of these parts: the frame of the console provides the component. Where
// nobody does, as in the app of an organization, the words of the link stand there.
import { getCurrentInstance, h, inject, onBeforeUnmount, render, watch, type Component, type InjectionKey, type Ref } from 'vue';
import { namedBy, type Named } from '../lib/named';

export interface ChipProps {
  named: Named;
  /** Those of the link, for what is not known. */
  words: string;
  /** In a field: it stands for its text there, and leads nowhere. */
  still?: boolean;
}
export const CHIP: InjectionKey<Component<ChipProps>> = Symbol('chip');

/** Draws the chips of a text that the page has as HTML, and again when that changes. */
export function useChips(host: Ref<HTMLElement | null>, html: () => string) {
  const Chip = inject(CHIP, null);
  if (!Chip) return;
  const { appContext } = getCurrentInstance()!;
  let places: HTMLElement[] = [];
  const clear = () => {
    for (const place of places) render(null, place);
    places = [];
  };
  watch([host, html], () => {
    clear();
    for (const place of host.value?.querySelectorAll<HTMLElement>('[data-named]') ?? []) {
      // A file can have such a place in its HTML, with anything for an address.
      const named = namedBy(place.dataset.named!);
      if (!named) continue;
      const chip = h(Chip, { named, words: place.textContent });
      chip.appContext = appContext;
      place.replaceChildren();
      render(chip, place);
      places.push(place);
    }
  }, { flush: 'post' });
  onBeforeUnmount(clear);
}
