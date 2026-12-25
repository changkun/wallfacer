import { describe, expect, it } from 'vitest';
import { dragged, fit, narrowFrame } from './windowFrame';

const room = { w: 1280, h: 800 };
const frame = { x: 400, y: 200, w: 380, h: 520 };

describe('the frame of the chat window', () => {
  it('keeps the window reachable when the browser becomes smaller', () => {
    const f = fit({ x: 1200, y: 790, w: 380, h: 520 }, { w: 700, h: 500 });
    expect(f.x).toBeLessThanOrEqual(700 - 48);
    expect(f.y).toBeLessThanOrEqual(500 - 48);
    expect(f.h).toBeLessThanOrEqual(500);
  });

  it('never puts the header above the browser window', () => {
    expect(dragged(frame, '', 0, -900, room).y).toBe(0);
  });

  it('leaves the opposite edge where it is', () => {
    const f = dragged(frame, 'nw', -50, -40, room);
    expect(f).toEqual({ x: 350, y: 160, w: 430, h: 560 });
  });

  it('stops at the smallest size without moving the far edge', () => {
    const f = dragged(frame, 'w', 300, 0, room);
    expect(f.w).toBe(300);
    expect(f.x + f.w).toBe(frame.x + frame.w);
  });
});

describe('the chat window on a small screen', () => {
  it('takes the width and leaves the top of the page free', () => {
    const f = narrowFrame({ w: 390, h: 844 });
    expect(f).toMatchObject({ x: 8, w: 374 });
    expect(f.y).toBeGreaterThan(48);
    expect(f.y + f.h).toBe(836);
  });
});
