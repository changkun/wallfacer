// Where a film is played: a hand that moves over the console, presses its real controls and
// writes into its real fields. Before each step it waits until the console shows what the step needs.

/** The console did not show something in time. The page around the window then goes on to the next film. */
export class Missed extends Error {}

/** What a step is about. It is looked for again whenever it is needed, because a list may have moved meanwhile. */
export interface Find { (): Element | null | undefined; /** What a person would call it. */ what: string }

const LOOK_MS = 60;
/** For how long a step waits for what it needs, unless it says so itself. */
const PATIENCE_MS = 12_000;
/** How long the hand takes for a short way and for a long one. */
const [SHORT_MS, LONG_MS] = [380, 900];
const PRESS_MS = 170;
/** How long a letter takes. A Chinese one is a word, or half of one. */
const [LETTER_MS, HAN_MS] = [30, 95];

const ARROW = '<svg width="22" height="22" viewBox="0 0 22 22" aria-hidden="true"><path d="M3.5 2.2 18 12.4l-6.6.9-3.6 5.8z" fill="#111" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>';

export const isSeen = (el: Element | null | undefined): el is Element => !!el?.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 0;

export class Stage {
  /** As on a phone, where a finger is no arrow. */
  readonly phone = matchMedia('(max-width: 640px)').matches;
  private readonly hand = document.createElement('div');
  private at = { x: innerWidth * 0.62, y: innerHeight * 0.72 };
  private going: Promise<void> = Promise.resolve();
  private go = () => {};

  constructor(private readonly ended: AbortSignal, private readonly began: () => void) {
    this.hand.className = this.phone ? 'film-hand film-hand--finger' : 'film-hand';
    this.hand.ariaHidden = 'true';
    if (!this.phone) this.hand.innerHTML = ARROW;
    this.place(0);
    document.body.append(this.hand);
    ended.addEventListener('abort', () => { this.go(); this.hand.remove(); }, { once: true });
  }

  /** Holds the film, and lets it go on. An agent that works meanwhile comes to its end. */
  hold(on: boolean) {
    this.go();
    this.going = on ? new Promise((go) => { this.go = go; }) : Promise.resolve();
  }

  /** The next part of the film begins. The page says below the window what it shows. */
  part() { this.began(); }

  async wait(ms: number) {
    for (let left = ms; left > 0; left -= LOOK_MS) {
      await new Promise((done) => { setTimeout(done, Math.min(left, LOOK_MS)); });
      await this.going;
      this.ended.throwIfAborted();
    }
  }

  /** Waits until something is there. */
  async seen(find: Find, patience = PATIENCE_MS): Promise<HTMLElement> {
    for (let left = patience; left > 0; left -= LOOK_MS) {
      const el = find();
      if (isSeen(el)) return el as HTMLElement;
      await this.wait(LOOK_MS);
    }
    throw new Missed(find.what);
  }

  /** Moves the hand to something, and after it when it has moved meanwhile. */
  async reach(find: Find, patience?: number): Promise<HTMLElement> {
    let el = await this.seen(find, patience);
    for (let tries = 0; tries < 4; tries++) {
      const { x, y } = middleOf(el);
      if (y < 0 || y > innerHeight || x < 0 || x > innerWidth) { el.scrollIntoView({ block: 'center', behavior: 'smooth' }); await this.wait(450); }
      const to = middleOf(el);
      const way = Math.hypot(to.x - this.at.x, to.y - this.at.y);
      if (way < 3) break;
      this.at = to;
      const ms = Math.min(LONG_MS, SHORT_MS + way * 0.7);
      this.place(ms);
      await this.wait(ms + 40);
      el = await this.seen(find, patience);
    }
    return el;
  }

  /** Presses a control, once it can be pressed. */
  async press(what: Find, patience?: number) {
    const find = Object.assign(() => { const el = what(); return el?.matches(':disabled') ? null : el; }, { what: what.what });
    await this.reach(find, patience);
    this.hand.classList.add('is-down');
    await this.wait(PRESS_MS);
    // It is what is there now that is pressed.
    const el = await this.seen(find, patience);
    for (const name of ['pointerdown', 'mousedown', 'pointerup', 'mouseup'] as const) {
      const Kind = name.startsWith('pointer') ? PointerEvent : MouseEvent;
      el.dispatchEvent(new Kind(name, { bubbles: true, cancelable: true, clientX: this.at.x, clientY: this.at.y }));
    }
    el.click();
    this.hand.classList.remove('is-down');
    await this.wait(PRESS_MS);
  }

  /** Writes a text into a field, a letter after the other. */
  async write(find: Find, text: string) {
    const { EditorView } = await import('@codemirror/view');
    await this.reach(find);
    for (const letter of text) {
      const el = await this.seen(find);
      if (el instanceof HTMLInputElement) {
        el.value += letter;
        el.dispatchEvent(new InputEvent('input', { bubbles: true, data: letter, inputType: 'insertText' }));
      } else {
        const view = EditorView.findFromDOM(el)!;
        const end = view.state.doc.length;
        view.dispatch({ changes: { from: end, insert: letter }, selection: { anchor: end + letter.length }, userEvent: 'input.type', scrollIntoView: true });
      }
      await this.wait(letter > '\u2e80' ? HAN_MS : LETTER_MS);
    }
  }

  /** Types into a program that hears each key, as a shell does. */
  async type(find: Find, text: string) {
    for (const letter of text) {
      const el = await this.seen(find);
      const [name, key, keyCode] = letter === '\n' ? ['keydown', 'Enter', 13] as const : ['keypress', letter, letter.charCodeAt(0)] as const;
      el.dispatchEvent(new KeyboardEvent(name, { key, keyCode, charCode: name === 'keypress' ? keyCode : 0, bubbles: true, cancelable: true }));
      await this.wait(LETTER_MS * 2);
    }
  }

  /** Scrolls until something is near the upper edge, as one does who reads on. */
  async show(find: Find, block: ScrollLogicalPosition = 'start') {
    (await this.seen(find)).scrollIntoView({ block, behavior: 'smooth' });
    await this.wait(700);
  }

  /** Closes what is open over the page. */
  async escape() {
    const over = [...document.querySelectorAll('[role="dialog"], [role="menu"], [role="listbox"], .pop')].filter(isSeen).at(-1) ?? document.body;
    over.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await this.wait(300);
  }

  private place(ms: number) {
    this.hand.style.transitionDuration = `${ms}ms`;
    this.hand.style.transform = `translate(${this.at.x}px, ${this.at.y}px)`;
  }
}

function middleOf(el: Element) {
  const { left, top, width, height } = el.getBoundingClientRect();
  // A long line is pressed where its words are.
  return { x: left + Math.min(width / 2, 90), y: top + Math.min(height / 2, 40) };
}
