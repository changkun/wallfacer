// The one bar over a page. The frame of the console draws it and names the page in it. What
// the page has as its head goes into two places there, through InBar: beside the name what is
// open, and at the right the tools.
import { computed, onScopeDispose, ref, shallowReactive, shallowRef, watchEffect } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import type { MenuItem } from './AppMenu.vue';
import type { IconName } from './icons';

export type Place = 'beside' | 'tools';

/** Where the places are, while there is a bar. The last one is beside that at the foot of a phone. */
export const places = { beside: shallowRef<HTMLElement | null>(null), tools: shallowRef<HTMLElement | null>(null), foot: shallowRef<HTMLElement | null>(null) };

/** The width of the bar in pixels, and 0 while it is not known. */
export const barWidth = ref(0);
const TIGHT = 560;
/** The bar has room for the controls of a page and not for their words, as on a phone. */
export const barIsTight = computed(() => barWidth.value > 0 && barWidth.value < TIGHT);

/** The name of the page, as the bar has it. */
export const nameInBar = ref('');

const headings = ref(0);
/** The page has a heading of its own, so the name in the bar is none. */
export const pageHasHeading = computed(() => headings.value > 0);

/** Says that a part of the page is its heading while has() is true. */
export function usePageHeading(has: () => boolean) {
  let counted = false;
  const count = (now: boolean) => {
    if (now !== counted) headings.value += now ? 1 : -1;
    counted = now;
  };
  watchEffect(() => count(has()));
  onScopeDispose(() => count(false));
}

/** What each part of the page says, in the order in which the parts came. */
function useSaid<T>() {
  const all = shallowReactive<(() => T)[]>([]);
  return {
    all,
    say(of: () => T) {
      all.push(of);
      onScopeDispose(() => { all.splice(all.indexOf(of), 1); });
    },
  };
}

/** Where the list is that an open thing belongs to, and what the way there is called. */
export interface WayBack {
  label: string;
  to: RouteLocationRaw;
  /** The thing stands in the place of that list or page, so the bar has the way back at every width, with its words, in place of the name of the page. */
  over?: boolean;
  /** With over: what the bar names is still there beside the thing, such as the list of the settings. The name stays, except where a narrow window has no room for both, and the way back is after it. */
  afterName?: boolean;
  /** The name of where it leads is needed to know what the thing is, so a phone has it beside the arrow. */
  named?: boolean;
  /** Goes there, where that is more than following the link. */
  leave?: () => void;
}
const things = useSaid<WayBack | boolean | undefined>();
/** The one thing that the page shows. */
export const oneThing = computed(() => things.all.map((of) => of()).findLast(Boolean) || undefined);
/** The way back from it, unless it is in no list. */
export const wayBack = computed(() => (typeof oneThing.value === 'object' ? oneThing.value : undefined));

/**
 * Says that the page shows one thing that a person reads or writes, such as a spec. A narrow
 * window then has the way back at the left of the bar, and a phone no bar at its foot. Where
 * the list is not beside the thing in a wide window either, as with an open task, a workflow or
 * a note, `over` gives that one the way back too.
 */
export const useOneThing = (of: () => WayBack | boolean | undefined) => { things.say(of); };

/** The parts of the one thing that a page shows, of which one is open. */
export interface Parts {
  label: string;
  parts: readonly { id: string; label: string; icon: IconName; /** How many things in it wait for the person. */ waits?: number }[];
  /** None is, while the page shows something beside them. */
  open: string | undefined;
  choose: (id: string) => void;
}
const divided = useSaid<Parts | undefined>();
export const partsAtFoot = computed(() => divided.all.map((of) => of()).findLast(Boolean));

/** Has the bar at the foot of a phone lead to the parts of a thing while that is open, as it leads to the pages otherwise. */
export const usePartsAtFoot = (of: () => Parts | undefined) => { divided.say(of); };

const cards = useSaid<boolean>();
/** What is below the bar has the ground of a card, and so has the bar. */
export const barIsOnCard = computed(() => cards.all.some((is) => is()));
export const useBarOnCard = (is: () => boolean) => { cards.say(is); };

/** A command of the page that a tight bar has in its menu. */
export interface BarCommand extends MenuItem {
  run: () => void;
  /** The state that its own button would show as a dot. */
  dot?: 'run' | 'warn';
}
const commands = useSaid<BarCommand[]>();
export const barCommands = computed(() => commands.all.flatMap((of) => of()));

/** Puts commands into the menu of a tight bar. A wide one does not show them, and the page has its own controls there. */
export const useBarCommands = (of: () => BarCommand[]) => { commands.say(of); };

/** The button of that menu, at which a panel opens that one of the commands asks for. */
export const barMenuButton = shallowRef<HTMLElement | null>(null);

/**
 * For a button of a page's bar that opens an AppPanel. A tight bar has a command in its menu in
 * place of the button, and the panel opens where the menu was.
 */
export function useBarPanel(command: () => Omit<BarCommand, 'run'>) {
  const open = ref(false);
  const button = ref<HTMLElement | null>(null);
  const anchor = computed(() => button.value ?? barMenuButton.value);
  useBarCommands(() => [{ ...command(), run: () => { open.value = true; } }]);
  return { open, button, anchor };
}
