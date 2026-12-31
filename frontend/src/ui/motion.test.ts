import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createApp, defineComponent, h, nextTick, reactive, ref, type App } from 'vue';
import AppDialog from './AppDialog.vue';
import AppSegments from './AppSegments.vue';
import { useGlide, useSlide } from './motion';

// Two lists side by side, each 100 wide and 200 high; a row is 50 high.
interface Move { el: HTMLElement; frames: Keyframe[]; options: KeyframeAnimationOptions; onfinish?: () => void; oncancel?: () => void; cancel: () => void }
let moves: Move[] = [];
let app: App | undefined;

const box = (left: number, top: number, width: number, height: number) => ({ left, top, width, height, right: left + width, bottom: top + height }) as DOMRect;
function boxOf(el: Element): DOMRect {
  const list = el.closest('ul');
  if (!list) return box(0, 0, 1000, 700);
  const left = [...document.querySelectorAll('ul')].indexOf(list) * 100;
  return el === list ? box(left, 0, 100, 200) : box(left, [...list.children].indexOf(el) * 50, 100, 50);
}

const lessMotion = (yes: boolean) => { vi.stubGlobal('matchMedia', () => ({ matches: yes, addEventListener() {}, removeEventListener() {} })); };

beforeEach(() => {
  moves = [];
  lessMotion(false);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) { return boxOf(this); });
  vi.spyOn(Element.prototype, 'animate').mockImplementation(function (this: Element, frames, options) {
    const move = { el: this as HTMLElement, frames, options, cancel: () => {} } as Move;
    moves.push(move);
    return move as unknown as Animation;
  });
});
afterEach(() => { app?.unmount(); document.body.innerHTML = ''; vi.restoreAllMocks(); vi.unstubAllGlobals(); });

function lists(left: string[], right: string[]) {
  const all = reactive({ left, right });
  const glide = ref<ReturnType<typeof useGlide>>();
  const Lists = defineComponent(() => {
    const root = ref<HTMLElement | null>(null);
    glide.value = useGlide(root, 'row', () => `${all.left.join()}|${all.right.join()}`);
    return () => h('div', { ref: root, id: 'root' }, [all.left, all.right].map((rows) => h('ul', rows.map((id) => h('li', { key: id, 'data-row': id }, id)))));
  });
  app = createApp(Lists);
  app.mount(document.body.appendChild(document.createElement('div')));
  return { all, placed: () => glide.value!.placed() };
}
const settle = async () => { await nextTick(); await nextTick(); };
const said = () => moves.map(({ el, frames }) => `${el.textContent} ${frames[0].transform ?? `opacity ${frames[0].opacity}`}`);
const laid = () => [...document.querySelectorAll<HTMLElement>('#root > li')];

describe('something below what changes its height', () => {
  /** Above it, one line or two; the box of a line is that of a row. */
  function below(first: number) {
    const above = ref(first);
    const Page = defineComponent(() => {
      const el = ref<HTMLElement | null>(null);
      useSlide(el, () => above.value);
      return () => h('ul', [...Array.from({ length: above.value }, (_, i) => h('li', { key: i })), h('li', { key: 'x', ref: el }, 'pages')]);
    });
    app = createApp(Page);
    app.mount(document.body.appendChild(document.createElement('div')));
    return above;
  }

  it('goes to its new place in one movement', async () => {
    const above = below(2);
    above.value = 1;
    await settle();
    expect(said()).toEqual(['pages translateY(50px)']);
  });

  it('is there at once for whoever wants less motion', async () => {
    lessMotion(true);
    const above = below(2);
    above.value = 1;
    await settle();
    expect(said()).toEqual([]);
  });
});

describe('a list whose order changes', () => {
  it('lets what stays glide from where it was', async () => {
    const { all } = lists(['a', 'b', 'c'], []);
    all.left = ['c', 'a', 'b'];
    await settle();
    expect(said()).toEqual(['c translate(0px, 100px)', 'a translate(0px, -50px)', 'b translate(0px, -50px)']);
    expect(laid()).toEqual([]);
  });

  it('carries over the page what goes to another list, and takes the copy away', async () => {
    const { all } = lists(['a', 'b'], ['c']);
    all.left = ['b'];
    all.right = ['a', 'c'];
    await settle();
    expect(said()).toEqual(['b translate(0px, 50px)', 'a translate(-100px, 0px)', 'a opacity 0', 'c translate(0px, -50px)']);
    const [copy] = laid();
    expect(copy).toBe(moves[1].el);
    expect(copy.inert).toBe(true);
    expect(copy.dataset.row).toBeUndefined();
    expect(copy.style.left).toBe('100px');
    expect(copy.style.zIndex, 'above the lists, and below a panel over the page').toBe('var(--z-moving)');
    moves[1].onfinish!();
    expect(laid()).toEqual([]);
    expect(document.querySelectorAll('[data-row="a"]')).toHaveLength(1);
  });

  it('lets what is new rise and what is gone fade', async () => {
    const { all } = lists(['a', 'b'], []);
    all.left = ['b', 'n'];
    await settle();
    expect(said()).toEqual(['b translate(0px, 50px)', 'n translateY(7px)', 'a opacity 1']);
    expect(laid().map((el) => el.textContent)).toEqual(['a']);
    moves[2].onfinish!();
    expect(laid()).toEqual([]);
  });

  it('moves nothing that is out of sight before and after', async () => {
    const { all } = lists(['a', 'b', 'c', 'd', 'e', 'f'], []);
    all.left = ['b', 'a', 'c', 'd', 'f', 'e'];
    await settle();
    expect(said()).toEqual(['b translate(0px, 50px)', 'a translate(0px, -50px)']);
  });

  it('lays nothing over the page for what its list had cut off', async () => {
    const { all } = lists(['a', 'b', 'c', 'd', 'e'], []);
    all.left = ['a', 'b', 'c'];
    all.right = ['e'];
    await settle();
    // d was the fourth and seen; e was the fifth, below the edge.
    expect(said()).toEqual(['e translateY(7px)', 'd opacity 1']);
  });

  it('sends to the end of a list what belongs further down than can be seen', async () => {
    const { all } = lists(['a'], ['b', 'c', 'd', 'e']);
    all.left = [];
    all.right = ['b', 'c', 'd', 'e', 'a'];
    await settle();
    expect(said()).toEqual(['a translate(-100px, -150px)', 'a opacity 0']);
    expect(moves[0].frames.at(-1)!.opacity).toBe(0);
    expect(laid()[0].style.top).toBe('150px');
  });

  it('keeps still what the person has dropped where it is', async () => {
    const { all, placed } = lists(['a', 'b'], []);
    placed();
    all.left = ['b', 'a'];
    await settle();
    expect(moves).toEqual([]);
    all.left = ['a', 'b'];
    await settle();
    expect(moves).toHaveLength(2);
  });

  it('keeps still for a person who asks for less motion, and when it is another list', async () => {
    const { all } = lists(['a', 'b'], []);
    lessMotion(true);
    all.left = ['b', 'a'];
    await settle();
    lessMotion(false);
    all.left = Array.from({ length: 13 }, (_, i) => `n${i}`);
    await settle();
    expect(moves).toEqual([]);
  });
});

describe('a dialog that is closed', () => {
  const page = () => {
    const shown = ref(true);
    // Its owner takes the whole component away, as the board does with an open task.
    app = createApp({ render: () => (shown.value ? h(AppDialog, { open: true, title: 'Task' }, { default: () => h('p', 'Text') }) : null) });
    app.mount(document.body.appendChild(document.createElement('div')));
    return shown;
  };
  const dialog = () => document.querySelector<HTMLElement>('.modal-overlay');

  it('fades where it was, scrolled as it was, and takes no press', async () => {
    const shown = page();
    await settle();
    document.querySelector('.dialog-body')!.scrollTop = 40;
    shown.value = false;
    await settle();
    expect(moves.map(({ el, frames }) => [el, frames])).toEqual([[dialog(), [{ opacity: 1 }, { opacity: 0 }]]]);
    expect(dialog()!.inert).toBe(true);
    // styles/motion.css stops with it the movement with which the dialog came.
    expect(dialog()!.classList).toContain('leaving');
    expect(document.querySelector('.dialog-body')!.scrollTop).toBe(40);
    moves[0].onfinish!();
    expect(dialog()).toBeNull();
  });

  it('is gone at once for a person who asks for less motion', async () => {
    const shown = page();
    await settle();
    lessMotion(true);
    shown.value = false;
    await settle();
    expect(dialog()).toBeNull();
    expect(moves).toEqual([]);
  });
});

describe('a choice', () => {
  it('slides the fill from the one before to the chosen one', async () => {
    const view = ref('b');
    app = createApp({ render: () => h('ul', [h(AppSegments, {
      label: 'View', options: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }], modelValue: view.value, 'onUpdate:modelValue': (v: string) => { view.value = v; },
    })]) });
    vi.mocked(Element.prototype.getBoundingClientRect).mockImplementation(function (this: Element) { return this.textContent === 'A' ? box(0, 0, 40, 24) : box(40, 0, 60, 24); });
    app.mount(document.body.appendChild(document.createElement('div')));
    await settle();
    expect(moves).toEqual([]);
    document.querySelector<HTMLElement>('button')!.click();
    await settle();
    expect(moves.map(({ el, frames, options }) => [el.textContent, frames[0].inset, options.pseudoElement])).toEqual([['A', '0px -60px 0px 40px', '::before']]);
  });
});
