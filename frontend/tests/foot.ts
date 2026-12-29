// The frame of the console on a phone, as far as the foot of the window is concerned: the page
// scrolls, and what it wants at the foot is in the place after it.
import { defineComponent, h, type Component } from 'vue';
import { useFootPlace } from '../src/ui/foot';
import FootPlace from '../src/ui/FootPlace.vue';

/** A page with the place at its foot. */
export const withFoot = (page: Component, props: Record<string, unknown> = {}) => defineComponent(() => {
  const { foot, room } = useFootPlace();
  return () => h('div', { style: room.value }, [h('div', { class: 'the-page' }, [h(page, props)]), h(FootPlace, { of: foot })]);
});

const inPlace = () => document.querySelector<HTMLElement>('.foot-place__in');
/** What is at the foot now, and shown. */
export const atFoot = () => [...inPlace()?.children ?? []].filter((e) => (e as HTMLElement).style.display !== 'none') as HTMLElement[];
/** The field at the foot. */
export const fieldAtFoot = () => atFoot().map((e) => e.querySelector<HTMLElement>('[role="textbox"], textarea')).find(Boolean) ?? null;
