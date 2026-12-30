// Places a panel beside its anchor on the screen, above the page and outside
// every container that scrolls or cuts off what overflows it. The panel unfolds
// from the corner at the anchor.
import { onBeforeUnmount, ref, watch, type CSSProperties, type Ref } from 'vue';

const GAP = 4;
const EDGE = 8;

export interface PlaceOptions {
  /** Puts the panel at the side of the anchor when there is room, and otherwise below or above it. */
  beside?: boolean;
  /** How much higher such a panel can become without leaving its place. It opens where there is room for that. */
  room?: number;
  /** Puts the panel above the anchor when there is room. What is below it is read next. */
  above?: boolean;
  /** Which edge of the anchor the panel lines up with. */
  align?: 'start' | 'end';
  /** Makes the panel at least as wide as the anchor. */
  matchWidth?: boolean;
  /** The panel scrolls beyond this height. */
  maxHeight?: number;
}

interface Size { width: number; height: number }
interface Box { top: number; bottom: number; left: number; right: number; width: number }
/** A part of the page, or something in it that has no element of its own. */
export interface Anchor { getBoundingClientRect: () => Box }

const UNFOLDS = { animation: 'unfold var(--dur-in) var(--ease-fluid)' };

/** Right of the anchor, or left of it when only there it fits, and as high as the anchor unless it would leave the screen. */
function atTheSide(anchor: Box, panel: Size, view: Size, room = 0): CSSProperties | undefined {
  const right = anchor.right + GAP;
  const left = [right, anchor.left - GAP - panel.width].find((x) => x >= EDGE && x + panel.width <= view.width - EDGE);
  if (left === undefined) return undefined;
  const top = Math.max(EDGE, Math.min(anchor.top, view.height - panel.height - room - EDGE));
  return {
    position: 'fixed',
    left: `${left}px`,
    top: `${top}px`,
    maxHeight: `${view.height - 2 * EDGE}px`,
    transformOrigin: `${left === right ? 'left' : 'right'} ${anchor.top - top}px`,
    ...UNFOLDS,
  };
}

/** The panel goes below the anchor, or above it when only there it fits. */
export function place(anchor: Box, panel: Size, view: Size, options: PlaceOptions = {}): CSSProperties {
  const side = options.beside && atTheSide(anchor, panel, view, options.room);
  if (side) return side;
  const below = view.height - anchor.bottom - GAP - EDGE;
  const above = anchor.top - GAP - EDGE;
  const wants = Math.min(panel.height, options.maxHeight ?? Infinity);
  const up = options.above ? wants <= above || above > below : wants > below && above > below;
  const wanted = options.align === 'end' ? anchor.right - panel.width : anchor.left;
  const left = Math.max(EDGE, Math.min(wanted, view.width - panel.width - EDGE));
  return {
    position: 'fixed',
    left: `${left}px`,
    ...(up ? { bottom: `${view.height - anchor.top + GAP}px` } : { top: `${anchor.bottom + GAP}px` }),
    maxHeight: `${Math.min(Math.max(up ? above : below, 80), options.maxHeight ?? Infinity)}px`,
    maxWidth: `${view.width - 2 * EDGE}px`,
    transformOrigin: `${options.align === 'end' ? 'right' : 'left'} ${up ? 'bottom' : 'top'}`,
    ...UNFOLDS,
    ...(options.matchWidth ? { minWidth: `${anchor.width}px` } : {}),
  };
}

/** Keeps the panel's style in step with the anchor while open() is true. */
export function usePlace(anchor: Ref<Anchor | null>, panel: Ref<HTMLElement | null>, open: () => boolean, options: PlaceOptions = {}): Ref<CSSProperties> {
  // Out of sight until the panel exists and can be measured.
  const style = ref<CSSProperties>({ position: 'fixed', visibility: 'hidden' });
  /** How high the panel was when it opened. The room for growing is counted from there, so that using it moves nothing. */
  let opened: number | undefined;

  function update() {
    if (!anchor.value || !panel.value) return;
    const { offsetWidth: width, scrollHeight: height } = panel.value;
    opened ??= height;
    const room = Math.max(0, opened + (options.room ?? 0) - height);
    style.value = place(anchor.value.getBoundingClientRect(), { width, height }, { width: innerWidth, height: innerHeight }, { ...options, room });
  }

  function follow(on: boolean) {
    const change = on ? 'addEventListener' : 'removeEventListener';
    window[change]('resize', update);
    window[change]('scroll', update, true);
  }

  // A panel at the side can grow beyond the screen, and its anchor is a part of the page that can change.
  const sizes = options.beside && typeof ResizeObserver !== 'undefined' ? new ResizeObserver(update) : undefined;

  watch([open, anchor, panel], ([now]) => {
    follow(now);
    sizes?.disconnect();
    opened = undefined;
    if (!now) return;
    for (const el of [anchor.value, panel.value]) if (el instanceof Element) sizes?.observe(el);
    update();
  }, { immediate: typeof window !== 'undefined', flush: 'post' });
  onBeforeUnmount(() => { follow(false); sizes?.disconnect(); });
  return style;
}
