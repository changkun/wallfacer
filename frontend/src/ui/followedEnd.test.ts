import { expect, it } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { show, stores } from '../../tests/page';
import { useFollowedEnd } from './followedEnd';

/** A pane of 100, of which a browser would not scroll past the end. */
async function open() {
  let height = 300;
  let shown = 100;
  let top = 0;
  let end!: ReturnType<typeof useFollowedEnd>;
  let pane!: HTMLElement;
  await show(defineComponent(() => {
    const frame = ref<HTMLElement | null>(null);
    end = useFollowedEnd(() => frame.value);
    const sized = (el: unknown) => {
      if (!(el instanceof HTMLElement) || pane) return;
      pane = el;
      Object.defineProperties(el, {
        scrollHeight: { get: () => height }, clientHeight: { get: () => shown },
        scrollTop: { get: () => top, set: (to: number) => { top = Math.max(0, Math.min(to, height - shown)); } },
      });
      frame.value = el;
    };
    return () => h('div', { ref: sized });
  }), { pinia: stores() });
  const told = () => pane.dispatchEvent(new Event('scroll'));
  return {
    end, told, top: () => top,
    grows: (to: number) => { height = to; top = Math.min(top, height - shown); },
    has: (room: number) => { shown = room; top = Math.min(top, height - shown); },
    scrolls: (to: number) => { pane.scrollTop = to; told(); },
  };
}

it('is followed though the pane has grown before the browser tells of the scrolling', async () => {
  const { end, told, grows, top } = await open();
  end.toEnd();
  grows(700);
  told();
  end.toEnd();
  expect(top()).toBe(600);
});

it('is followed when the pane was shorter for a moment', async () => {
  const { end, told, grows, top } = await open();
  end.toEnd();
  grows(200);
  end.toEnd();
  grows(700);
  told();
  end.toEnd();
  expect(top()).toBe(600);
});

it('is followed when the text got shorter and what stands below it higher in one moment', async () => {
  const { end, told, grows, has, top } = await open();
  end.toEnd();
  grows(280);
  has(60);
  told();
  expect(top()).toBe(220);
});

it('is left when the person scrolls up, also by a little, and followed again from near the end', async () => {
  const { end, grows, scrolls, top } = await open();
  end.toEnd();
  scrolls(190);
  grows(400);
  end.toEnd();
  expect(top()).toBe(190);
  scrolls(270);
  grows(500);
  end.toEnd();
  expect(top()).toBe(400);
});

it('is gone to from anywhere, and left alone in a pane that was filled at once', async () => {
  const { end, scrolls, top } = await open();
  end.stay();
  end.toEnd();
  expect(top()).toBe(0);
  end.follow();
  expect(top()).toBe(200);
  scrolls(20);
  end.toEnd();
  expect(top()).toBe(20);
});
