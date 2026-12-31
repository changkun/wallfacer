// Movement that a style cannot say, because it depends on where a thing was a
// moment ago: a card that goes to another column, the fill under the chosen
// tab. What a style can say is in styles/motion.css.
//
// Nothing here changes what is on the page. The page is at its end at once, and
// the movement is laid over it, so a press during it reaches the right place.
import { nextTick, watch, type Ref } from 'vue';

const EASING = 'cubic-bezier(0.22, 1, 0.36, 1)';
const GOES: KeyframeAnimationOptions = { duration: 280, easing: EASING };
const COMES: KeyframeAnimationOptions = { duration: 180, easing: EASING };
const LEAVES: KeyframeAnimationOptions = { duration: 120, easing: 'ease-out' };

/** Whether the system asks for less motion. Styles need not ask; see base.css. */
const lessMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
/** Whether nobody would see el move. */
const unseen = (el: Element | null) => !el || document.hidden || !el.getClientRects().length;

/** Brings an element of a scrolling page into view, in one movement. */
export function bringIntoView(el: Element | undefined, where: ScrollIntoViewOptions) {
  el?.scrollIntoView({ behavior: lessMotion() ? 'auto' : 'smooth', ...where });
}

/** Shows an element that is no longer part of the page until its movement ends. */
function lay(el: HTMLElement, on: Element, frames: Keyframe[], timing: KeyframeAnimationOptions) {
  el.inert = true;
  el.classList.add('leaving');
  on.append(el);
  const animation = el.animate(frames, timing);
  animation.onfinish = animation.oncancel = () => el.remove();
}
const FADES: Keyframe[] = [{ opacity: 1 }, { opacity: 0 }];

// --- What lies over the page --------------------------------------------------

const scrolled = new WeakMap<HTMLElement, [Element, number][]>();

/**
 * v-fade, for what is teleported to the body: taken off the page, it fades where
 * it was. A <Transition> would not do, since it lets go at once when the
 * component around it goes as well.
 */
export const vFade = {
  beforeUnmount(el: HTMLElement) {
    scrolled.set(el, [...el.querySelectorAll('*')].filter((e) => e.scrollTop).map((e) => [e, e.scrollTop]));
  },
  unmounted(el: HTMLElement) {
    if (lessMotion() || document.hidden) return;
    lay(el, document.body, FADES, LEAVES);
    for (const [part, top] of scrolled.get(el) ?? []) part.scrollTop = top;
  },
};

// --- A list -------------------------------------------------------------------

interface Box { left: number; top: number; width: number; height: number }
interface Edges { top: number; bottom: number; left: number; right: number }
interface Place {
  el: HTMLElement;
  at: Box;
  /** Whether all of it can be seen, and whether any of it can. */
  seen: boolean;
  partly: boolean;
  /** Where it is, or the end of its list that is nearest to it when the list is scrolled away from it. */
  near: Box;
}

/** Beyond this many, it is another list and not the same one with a change. */
const MANY = 12;

/**
 * Shows what happened to a list when its order changes: what stays glides to its
 * new place, what is new rises, and what is gone fades. The elements are those
 * under root with the attribute data-<key>, whose value names the thing, so that
 * a thing is followed into another list under root as well. When its place there
 * is out of sight, it goes to the end of the list and fades.
 */
export function useGlide(root: Ref<HTMLElement | null>, key: string, order: () => string) {
  const moving = new WeakMap<HTMLElement, Animation>();
  let placed = false;

  const elements = () => [...root.value?.querySelectorAll<HTMLElement>(`[data-${key}]`) ?? []];

  function places(): Map<string, Place> {
    const frames = new Map<Element | null, Edges>();
    return new Map(elements().map((el) => {
      const at = el.getBoundingClientRect();
      const frame = frameOf(el.parentElement, root.value!, frames);
      const { left, top, width, height } = at;
      return [el.dataset[key]!, {
        el, at,
        seen: top >= frame.top && at.bottom <= frame.bottom && left >= frame.left && at.right <= frame.right,
        partly: top < frame.bottom && at.bottom > frame.top && left < frame.right && at.right > frame.left,
        near: { left, top: Math.max(frame.top, Math.min(top, frame.bottom - height)), width, height },
      }];
    }));
  }

  function layAt(at: Box, el: HTMLElement, frames: Keyframe[], timing: KeyframeAnimationOptions) {
    el.removeAttribute(`data-${key}`);
    Object.assign(el.style, { position: 'fixed', zIndex: 'var(--z-moving)', margin: '0', left: `${at.left}px`, top: `${at.top}px`, width: `${at.width}px`, height: `${at.height}px`, contentVisibility: 'visible' });
    lay(el, root.value!, frames, timing);
  }

  function show(before: Map<string, Place>) {
    const added = elements().filter((el) => before.get(el.dataset[key]!)?.el !== el);
    if (added.length > MANY) return;
    // What is laid out only where it is seen has no size of its own yet.
    for (const el of added) el.style.contentVisibility = 'visible';
    // From where it is seen to where it belongs, not to where it is on its way.
    for (const { el } of before.values()) moving.get(el)?.cancel();
    const after = places();
    for (const el of added) el.style.contentVisibility = '';
    const gone = [...before].filter(([id]) => !after.has(id));
    if (gone.length > MANY) return;

    for (const [id, now] of after) {
      const was = before.get(id);
      if (was?.el === now.el) {
        const from = (was.partly || now.partly) && way(was.at, now.at);
        if (from) moving.set(now.el, now.el.animate([{ transform: from }, { transform: 'none' }], GOES));
      } else if (was?.seen) {
        // Its list cuts off what overflows, so it travels over the lists.
        const arrives = now.seen ? [{ transform: 'none' }] : [{ opacity: 1, offset: 0.85 }, { transform: 'none', opacity: 0 }];
        layAt(now.near, now.el.cloneNode(true) as HTMLElement, [{ transform: way(was.at, now.near), opacity: 1 }, ...arrives], GOES);
        now.el.animate([{ opacity: 0 }, { opacity: 0 }], GOES);
      } else {
        now.el.animate([{ opacity: 0, transform: 'translateY(7px)' }, { opacity: 1, transform: 'none' }], COMES);
      }
    }
    for (const [, { el, at, seen }] of gone) if (seen) layAt(at, el, FADES, LEAVES);
  }

  watch(order, async () => {
    const still = placed || lessMotion() || unseen(root.value);
    placed = false;
    if (still) return;
    const before = places();
    await nextTick();
    show(before);
  });

  return {
    /** The next change is one that the person made by dragging: it is where it was dropped. */
    placed() { placed = true; },
  };
}

/** Moves what is at `to` back to `from`, or is empty where they are the same place. */
function way(from: Box, to: Box): string {
  const [x, y] = [from.left - to.left, from.top - to.top];
  return x || y ? `translate(${x}px, ${y}px)` : '';
}

/** What can be seen of the content of el, given everything that cuts it off up to root. */
function frameOf(el: Element | null, root: Element, known: Map<Element | null, Edges>): Edges {
  const found = known.get(el);
  if (found) return found;
  let frame: Edges = { top: 0, left: 0, bottom: innerHeight, right: innerWidth };
  if (el) {
    const own = el.getBoundingClientRect();
    const outer = el === root ? frame : frameOf(el.parentElement, root, known);
    frame = { top: Math.max(own.top, outer.top), left: Math.max(own.left, outer.left), bottom: Math.min(own.bottom, outer.bottom), right: Math.min(own.right, outer.right) };
  }
  known.set(el, frame);
  return frame;
}

// --- One thing --------------------------------------------------------------------

/** Has an element go up or down to its new place when something changes what is above it. */
export function useSlide(el: Ref<HTMLElement | null>, when: () => unknown) {
  watch(when, async () => {
    if (lessMotion() || unseen(el.value)) return;
    const from = el.value!.getBoundingClientRect().top;
    await nextTick();
    const by = from - (el.value?.getBoundingClientRect().top ?? from);
    if (by) el.value!.animate([{ transform: `translateY(${by}px)` }, { transform: 'none' }], COMES);
  });
}

// --- A choice -----------------------------------------------------------------

const CHOSEN = '[aria-current], [aria-selected="true"], [aria-pressed="true"], [aria-checked="true"]';
const chosen = new WeakMap<HTMLElement, HTMLElement | null>();

/**
 * v-marker, for a row or a column of which one is chosen: the fill under the
 * chosen one slides over from the one before. The fill is its ::before.
 */
function follow(row: HTMLElement) {
  const [from, to] = [chosen.get(row), row.querySelector<HTMLElement>(CHOSEN)];
  chosen.set(row, to);
  if (!from?.isConnected || !to || from === to || lessMotion() || unseen(to)) return;
  const [a, b] = [from.getBoundingClientRect(), to.getBoundingClientRect()];
  to.animate(
    [{ inset: `${a.top - b.top}px ${b.right - a.right}px ${b.bottom - a.bottom}px ${a.left - b.left}px` }, { inset: '0px' }],
    { ...GOES, pseudoElement: '::before' },
  );
}
export const vMarker = { mounted: follow, updated: follow };
