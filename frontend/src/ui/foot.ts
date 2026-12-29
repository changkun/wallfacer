// The foot of a phone, where the thumb is. The frame of the console, every dialog and the window
// of the chat have a place there (FootPlace). What a page wants in it goes there through AtFoot:
// the field in which the person writes, and the main step of what is open.
import { computed, inject, provide, ref, shallowReactive, shallowRef, type ComputedRef, type InjectionKey, type Ref } from 'vue';

/**
 * A field: there is one at a time, the last that was asked for. A step stands above the field while
 * nobody writes. A button floats over the page, which has no ground there then.
 */
export type AtFootAs = 'field' | 'step' | 'button';

export interface Foot {
  /** Where it is, while it is drawn. */
  el: Ref<HTMLElement | null>;
  /** How much of the page it covers in pixels, with what is below it. */
  height: Ref<number>;
  has: { id: symbol; as: AtFootAs }[];
}

const FOOT: InjectionKey<Foot> = Symbol('foot');
const AT_FOOT: InjectionKey<ComputedRef<boolean>> = Symbol('at foot');

/** For whoever draws a FootPlace. The end of what scrolls behind it leaves `room` free, as `--foot-room`. */
export function useFootPlace() {
  const foot: Foot = { el: shallowRef(null), height: ref(0), has: shallowReactive([]) };
  provide(FOOT, foot);
  return { foot, room: computed(() => (foot.height.value ? { '--foot-room': `${foot.height.value}px` } : undefined)) };
}
export const useFoot = () => inject(FOOT, null);
export const fieldOf = (foot: Foot) => foot.has.findLast((it) => it.as === 'field')?.id;

export const provideAtFoot = (is: ComputedRef<boolean>) => provide(AT_FOOT, is);
const elsewhere = computed(() => false);
/** Whether this part of a page is at the foot, for a field that is another there. */
export const useIsAtFoot = () => inject(AT_FOOT, elsewhere);
