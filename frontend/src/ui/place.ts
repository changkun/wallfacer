// Places a panel beside its anchor on the screen, above the page and outside
// every container that scrolls or cuts off what overflows it. The panel unfolds
// from the corner at the anchor.
import { onBeforeUnmount, ref, watch, type CSSProperties, type Ref } from 'vue';

const GAP = 4;
const EDGE = 8;

export interface PlaceOptions {
  /** Which edge of the anchor the panel lines up with. */
  align?: 'start' | 'end';
  /** Makes the panel at least as wide as the anchor. */
  matchWidth?: boolean;
  /** The panel scrolls beyond this height. */
  maxHeight?: number;
}

interface Box { top: number; bottom: number; left: number; right: number; width: number }

/** The panel goes below the anchor, or above it when only there it fits. */
export function place(anchor: Box, panel: { width: number; height: number }, view: { width: number; height: number }, options: PlaceOptions = {}): CSSProperties {
  const below = view.height - anchor.bottom - GAP - EDGE;
  const above = anchor.top - GAP - EDGE;
  const wants = Math.min(panel.height, options.maxHeight ?? Infinity);
  const up = wants > below && above > below;
  const wanted = options.align === 'end' ? anchor.right - panel.width : anchor.left;
  const left = Math.max(EDGE, Math.min(wanted, view.width - panel.width - EDGE));
  return {
    position: 'fixed',
    left: `${left}px`,
    ...(up ? { bottom: `${view.height - anchor.top + GAP}px` } : { top: `${anchor.bottom + GAP}px` }),
    maxHeight: `${Math.min(Math.max(up ? above : below, 80), options.maxHeight ?? Infinity)}px`,
    maxWidth: `${view.width - 2 * EDGE}px`,
    transformOrigin: `${options.align === 'end' ? 'right' : 'left'} ${up ? 'bottom' : 'top'}`,
    animation: 'unfold var(--dur-in) var(--ease-fluid)',
    ...(options.matchWidth ? { minWidth: `${anchor.width}px` } : {}),
  };
}

/** Keeps the panel's style in step with the anchor while open() is true. */
export function usePlace(anchor: Ref<HTMLElement | null>, panel: Ref<HTMLElement | null>, open: () => boolean, options: PlaceOptions = {}): Ref<CSSProperties> {
  // Out of sight until the panel exists and can be measured.
  const style = ref<CSSProperties>({ position: 'fixed', visibility: 'hidden' });

  function update() {
    if (!anchor.value || !panel.value) return;
    const { offsetWidth: width, scrollHeight: height } = panel.value;
    style.value = place(anchor.value.getBoundingClientRect(), { width, height }, { width: innerWidth, height: innerHeight }, options);
  }

  function follow(on: boolean) {
    const change = on ? 'addEventListener' : 'removeEventListener';
    window[change]('resize', update);
    window[change]('scroll', update, true);
  }

  watch(open, (now) => {
    follow(now);
    if (now) update();
  }, { immediate: typeof window !== 'undefined', flush: 'post' });
  onBeforeUnmount(() => follow(false));
  return style;
}
