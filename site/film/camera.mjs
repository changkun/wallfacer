// The camera: a page whose time only goes on when a picture is taken, so that
// every movement has its place in each thirtieth of a second, however long the
// computer needs for the picture.
//
// Three clocks are held. Playwright's clock has the timers and the frames of
// the page's scripts, inPage() below the animations and transitions of its
// styles, and scrolling is done here, step by step. The date is the real one,
// because the page compares it with the times of the server.
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { writeFileSync } from 'node:fs';

export const FPS = 30;
const ease = (t) => (t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2);

/** Runs in the page before its own scripts. */
function inPage(phone) {
  const seen = new WeakMap();
  let mark;
  let ring;
  // Each shape with the point that points.
  const SHAPES = {
    arrow: [[3, 2], 'M3 2 L3 18.2 L7.2 14.4 L10 20.8 L13 19.5 L10.2 13.3 L15.8 13.3 Z'],
    hand: [[9.5, 2], 'M8 3.6a1.6 1.6 0 0 1 3.2 0V10l.3-.1V8.7a1.5 1.5 0 0 1 3 0v1.6l.3-.1a1.4 1.4 0 0 1 2.7.3v.9a1.3 1.3 0 0 1 2.5.4V16c0 3.6-2.4 6-5.9 6-2.900 0-4.500-1.200-5.900-3.500L5.300 14.200c-.9-1.500 1-2.800 2.200-1.600L8 13.200Z'],
    text: [[12, 12], 'M9 4h2.200c.4 0 .8.4.8.8 0-.4.4-.8.8-.8H15v1.600h-1.500c-.4 0-.7.3-.7.7v11.400c0 .4.3.7.7.7H15V20h-2.200c-.4 0-.8-.4-.8-.8 0 .4-.4.8-.8.8H9v-1.600h1.500c.4 0 .7-.3.7-.7V6.300c0-.4-.3-.7-.7-.7H9Z'],
  };
  const shapeAt = (x, y) => {
    const el = document.elementFromPoint(x, y);
    const cursor = el ? getComputedStyle(el).cursor : 'auto';
    if (cursor === 'pointer') return 'hand';
    if (cursor === 'text' || (cursor === 'auto' && el?.matches('input:not([type=checkbox])'))) return 'text';
    return 'arrow';
  };
  const add = (style) => {
    const el = document.createElement('div');
    Object.assign(el.style, { position: 'fixed', left: '0', top: '0', zIndex: '2147483647', pointerEvents: 'none', ...style });
    document.documentElement.append(el);
    return el;
  };
  const setUp = () => {
    // The bar of a field blinks, and a tap flashes, by the clock of the browser,
    // which nobody holds.
    const sheet = new CSSStyleSheet();
    sheet.replaceSync('* { caret-animation: manual !important; -webkit-tap-highlight-color: transparent !important; }');
    document.adoptedStyleSheets.push(sheet);
    const dark = document.documentElement.dataset.theme === 'dark' || matchMedia('(prefers-color-scheme: dark)').matches;
    const line = dark ? '255, 255, 255' : '30, 30, 30';
    ring = add({ width: '36px', height: '36px', margin: '-18px 0 0 -18px', borderRadius: '50%', border: `1.5px solid rgba(${line}, 0.55)`, boxSizing: 'border-box', opacity: '0' });
    mark = phone
      ? add({ width: '36px', height: '36px', margin: '-18px 0 0 -18px', borderRadius: '50%', background: `rgba(${line}, 0.22)`, border: `1.5px solid rgba(${line}, 0.4)`, boxSizing: 'border-box', opacity: '0' })
      : add({ width: '26px', height: '26px', filter: 'drop-shadow(0 1px 1.5px rgba(0, 0, 0, 0.35))' });
  };
  window.__film = {
    show(on) { mark.style.visibility = ring.style.visibility = on ? '' : 'hidden'; },
    /** One frame on: `ms` for what moves by itself, and where the pointer is. */
    step(ms, { x, y, strength, ripple }) {
      if (!mark) setUp();
      for (const a of document.getAnimations()) {
        const at = (seen.get(a) ?? -ms) + ms;
        seen.set(a, at);
        const end = a.effect?.getComputedTiming().endTime ?? 0;
        if (at >= end) a.finish();
        else { a.pause(); a.currentTime = at; }
      }
      if (phone) {
        mark.style.opacity = strength;
        mark.style.transform = `translate(${x}px, ${y}px) scale(${1.25 - 0.25 * strength})`;
      } else {
        const shape = shapeAt(x, y);
        if (mark.dataset.shape !== shape) {
          mark.dataset.shape = shape;
          mark.innerHTML = `<svg viewBox="0 0 24 24" width="26" height="26"><path d="${SHAPES[shape][1]}" fill="#111" stroke="#fff" stroke-width="1.3" stroke-linejoin="round" paint-order="stroke"/></svg>`;
        }
        const [hx, hy] = SHAPES[shape][0].map((n) => (n * 26) / 24);
        mark.style.transform = `translate(${x - hx}px, ${y - hy}px) scale(${1 - 0.1 * strength})`;
        mark.style.transformOrigin = `${hx}px ${hy}px`;
      }
      ring.style.opacity = ripple ? 1 - ripple : 0;
      ring.style.transform = `translate(${x}px, ${y}px) scale(${0.35 + 0.85 * ripple})`;
    },
  };
  // A smooth scroll of the browser has a clock of its own as well.
  const native = Element.prototype.scrollIntoView;
  Element.prototype.scrollIntoView = function scrollIntoView(how) {
    if (how?.behavior !== 'smooth') return native.call(this, how);
    const host = this.parentElement;
    const [from, to] = [host.scrollLeft, host.scrollLeft + this.getBoundingClientRect().left - host.getBoundingClientRect().left];
    const begun = performance.now();
    host.style.scrollSnapType = 'none';
    const go = () => {
      const t = Math.min(1, (performance.now() - begun) / 420);
      host.scrollLeft = from + (to - from) * (1 - (1 - t) ** 3);
      if (t < 1) requestAnimationFrame(go);
      else host.style.scrollSnapType = '';
    };
    return requestAnimationFrame(go);
  };
}

export class Camera {
  frames = 0;
  marks = [];
  at = { x: 0, y: 0, strength: 0, ripple: 0 };
  #rippling = 0;

  static async open(context, { phone, start, master }) {
    const camera = new Camera();
    camera.phone = phone;
    Object.assign(camera.at, start);
    await context.addInitScript(inPage, phone);
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    await page.clock.install({ time: Date.now() });
    camera.page = page;
    camera.cdp = await context.newCDPSession(page);
    camera.film = spawn('ffmpeg', ['-v', 'error', '-y', '-f', 'image2pipe', '-c:v', 'png', '-framerate', String(FPS), '-i', '-', '-c:v', 'libx264rgb', '-qp', '0', '-preset', 'ultrafast', master], { stdio: ['pipe', 'inherit', 'inherit'] });
    return camera;
  }

  /** From here on the page stands still between two pictures. */
  async hold() { await this.page.clock.pauseAt(Date.now() + 1000); }

  async #step(ms) {
    if (this.#rippling) {
      this.#rippling += ms / 420;
      if (this.#rippling >= 1) this.#rippling = 0;
    }
    this.at.ripple = this.#rippling;
    await this.page.clock.setSystemTime(Date.now());
    await this.page.clock.runFor(ms);
    await this.page.evaluate(([t, at]) => window.__film.step(t, at), [ms, this.at]);
  }

  /** Takes one picture. */
  async frame() {
    const ms = Math.round(((this.frames + 1) * 1000) / FPS) - Math.round((this.frames * 1000) / FPS);
    await this.#step(ms);
    const { data } = await this.cdp.send('Page.captureScreenshot', { format: 'png', optimizeForSpeed: true });
    if (!this.film.stdin.write(Buffer.from(data, 'base64'))) await once(this.film.stdin, 'drain');
    this.frames++;
  }

  /** Keeps the page as it is as a picture, without the pointer. */
  async still(file) {
    const show = (on) => this.page.evaluate((v) => window.__film.show(v), on);
    await this.#step(0); // it draws the pointer the first time
    await show(false);
    const { data } = await this.cdp.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(file, Buffer.from(data, 'base64'));
    await show(true);
  }

  async wait(seconds) { for (let i = Math.round(seconds * FPS); i > 0; i--) await this.frame(); }

  /** Goes on without pictures until ready() says so. This is how waiting is cut. */
  async cut(ready, what) {
    const last = Date.now() + 60_000;
    while (!await ready()) {
      if (Date.now() > last) throw new Error(`waited in vain for ${what}`);
      await this.#step(50);
      await new Promise((r) => { setTimeout(r, 20); });
    }
  }

  mark(name) { this.marks.push({ name, start: Math.round((this.frames / FPS) * 100) / 100 }); }

  async #center(target, { dx = 0.5, dy = 0.5 } = {}) {
    if (!target.boundingBox) return target;
    const b = await target.boundingBox();
    if (!b) throw new Error(`not on the page: ${target}`);
    return { x: b.x + b.width * dx, y: b.y + b.height * dy };
  }

  /** The pointer goes to a control, a little longer the farther it is. */
  async move(target, where, seconds) {
    if (this.phone) return;
    const to = await this.#center(target, where);
    const from = { x: this.at.x, y: this.at.y };
    const far = Math.hypot(to.x - from.x, to.y - from.y);
    const n = Math.round((seconds ?? 0.32 + far / 2200) * FPS);
    // A hand moves in a slight arc.
    const bend = Math.min(26, far * 0.05);
    for (let i = 1; i <= n; i++) {
      const t = ease(i / n);
      const side = Math.sin(Math.PI * t) * bend;
      this.at.x = from.x + (to.x - from.x) * t - ((to.y - from.y) / (far || 1)) * side;
      this.at.y = from.y + (to.y - from.y) * t + ((to.x - from.x) / (far || 1)) * side;
      await this.page.mouse.move(this.at.x, this.at.y);
      await this.frame();
    }
  }

  /** Goes there and presses. What `then` does comes before the next picture. */
  async press(target, where, then = async () => {}) {
    if (this.phone) {
      Object.assign(this.at, await this.#center(target, where));
      for (const s of [0.35, 0.7, 1]) { this.at.strength = s; await this.frame(); }
      await this.page.touchscreen.tap(this.at.x, this.at.y);
      await then();
      this.#rippling = 0.01;
      for (const s of [1, 0.7, 0.35, 0]) { this.at.strength = s; await this.frame(); }
      return;
    }
    await this.move(target, where);
    await this.wait(0.1);
    await this.page.mouse.down();
    this.#rippling = 0.01;
    this.at.strength = 1;
    await this.wait(0.07);
    await this.page.mouse.up();
    await then();
    this.at.strength = 0;
  }

  /** Types a character a frame, with a short stop after a sentence. */
  async type(text) {
    for (const c of text) {
      await this.page.keyboard.type(c);
      await this.frame();
      if (c === '.' || c === '\n') await this.wait(0.12);
    }
  }

  /** Scrolls the element that holds target until it is `top` below its upper edge; without a top, to its end. */
  async scroll(target, top, seconds) {
    const host = await target.evaluateHandle((el) => {
      let at = el.parentElement;
      while (at && !(/(auto|scroll)/.test(getComputedStyle(at).overflowY) && at.scrollHeight > at.clientHeight)) at = at.parentElement;
      return at;
    });
    const [from, to] = await host.evaluate((el, [t, below]) => {
      const goal = el.scrollTop + t.getBoundingClientRect().top - el.getBoundingClientRect().top - (below ?? -Infinity);
      return [el.scrollTop, Math.max(0, Math.min(goal, el.scrollHeight - el.clientHeight))];
    }, [await target.elementHandle(), top]);
    const n = Math.round((seconds ?? 0.45 + Math.abs(to - from) / 1600) * FPS);
    const y = this.at.y;
    if (this.phone) Object.assign(this.at, { x: 300, y: to > from ? 560 : 330 });
    const begin = this.at.y;
    for (let i = 1; i <= n; i++) {
      const at = from + (to - from) * ease(i / n);
      await host.evaluate((el, v) => { el.scrollTop = v; }, at);
      if (this.phone) {
        this.at.y = begin - Math.max(-200, Math.min(200, at - from));
        this.at.strength = Math.min(1, i / 4, (n - i) / 4);
      } else {
        // What lies under a pointer that rests changes with the scroll.
        await this.page.mouse.move(this.at.x, y + (i % 2) * 0.01);
      }
      await this.frame();
    }
  }

  async close() {
    this.film.stdin.end();
    const [code] = await once(this.film, 'close');
    if (code) throw new Error(`ffmpeg ended with ${code}`);
  }
}
