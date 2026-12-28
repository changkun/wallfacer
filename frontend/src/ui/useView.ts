// Moves the part that is in sight. One finger, the mouse or the wheel moves it; two
// fingers, the wheel with Ctrl and the buttons of ViewTools.vue make it larger.
import { onBeforeUnmount, onMounted, reactive, ref, type Ref } from 'vue';
import { zoom, type Point, type Size, type View } from './view';

interface Shown {
  /** The view that has everything in sight. */
  whole: (area: Size) => View;
  /** The area has another size, and everything is shown in it again. */
  onSize?: () => void;
  /** What is under the pointer and moves in place of the view, by points of the screen. */
  grab?: (e: PointerEvent) => ((by: Point) => void) | undefined;
}

const gap = ([a, b]: Point[]) => Math.hypot(a.x - b.x, a.y - b.y) || 1;
const middle = ([a, b]: Point[]) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });

export function useView(area: Ref<HTMLElement | null>, { whole, onSize, grab }: Shown) {
  const size = reactive<Size>({ width: 800, height: 600 });
  const view = ref<View>({ x: 0, y: 0, scale: 1 });
  /** Whether the person has chosen the part in sight. */
  let chosen = false;

  function showAll() {
    view.value = whole(size);
    chosen = false;
  }
  function choose(to: View) {
    view.value = to;
    chosen = true;
  }
  const zoomBy = (by: number) => choose(zoom(view.value, by, { x: size.width / 2, y: size.height / 2 }));
  const moveBy = ({ x, y }: Point) => choose({ ...view.value, x: view.value.x + x, y: view.value.y + y });

  function measure() {
    const el = area.value;
    if (!el?.clientWidth || !el.clientHeight) return;
    if (el.clientWidth === size.width && el.clientHeight === size.height) return;
    [size.width, size.height] = [el.clientWidth, el.clientHeight];
    if (chosen) return;
    onSize?.();
    showAll();
  }
  let resized: ResizeObserver | undefined;
  onMounted(() => {
    measure();
    resized = new ResizeObserver(measure);
    resized.observe(area.value!);
  });
  onBeforeUnmount(() => resized?.disconnect());

  const fingers = new Map<number, Point>();
  let drag: { grabbed?: (by: Point) => void; start: Point; origin: Point; going: boolean } | null = null;
  const local = (e: { clientX: number; clientY: number }): Point => {
    const box = area.value!.getBoundingClientRect();
    return { x: e.clientX - box.left, y: e.clientY - box.top };
  };

  function pointerdown(e: PointerEvent) {
    if (e.button) return;
    fingers.set(e.pointerId, local(e));
    drag = fingers.size > 1 ? null : { grabbed: grab?.(e), start: local(e), origin: view.value, going: false };
  }
  function pointermove(e: PointerEvent) {
    const before = [...fingers.values()];
    if (!fingers.has(e.pointerId)) return;
    const now = local(e);
    fingers.set(e.pointerId, now);
    if (before.length > 1) {
      const after = [...fingers.values()];
      const [from, to] = [middle(before), middle(after)];
      const zoomed = zoom(view.value, gap(after) / gap(before), from);
      choose({ ...zoomed, x: zoomed.x + to.x - from.x, y: zoomed.y + to.y - from.y });
      return;
    }
    if (!drag) return;
    const by = { x: now.x - drag.start.x, y: now.y - drag.start.y };
    if (!drag.going) {
      // A press that trembles is still a press.
      if (Math.hypot(by.x, by.y) < 5) return;
      drag.going = true;
      area.value!.setPointerCapture?.(e.pointerId);
    }
    chosen = true;
    if (drag.grabbed) drag.grabbed(by);
    else choose({ ...view.value, x: drag.origin.x + by.x, y: drag.origin.y + by.y });
  }
  function letGo(e: PointerEvent) {
    fingers.delete(e.pointerId);
    drag = null;
  }
  function wheel(e: WheelEvent) {
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) choose(zoom(view.value, Math.exp(-e.deltaY / 200), local(e)));
    else moveBy({ x: -e.deltaX, y: -e.deltaY });
  }

  /** What a key does to the size of what is in sight. Says whether it does something. */
  function pressed(key: string): boolean {
    if (key === '+' || key === '=') zoomBy(1.3);
    else if (key === '-') zoomBy(1 / 1.3);
    else if (key === '0') showAll();
    else return false;
    return true;
  }

  return { view, size, showAll, zoomBy, moveBy, pressed, on: { wheel, pointerdown, pointermove, pointerup: letGo, pointercancel: letGo } };
}
