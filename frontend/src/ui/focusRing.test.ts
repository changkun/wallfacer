import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { ringForKeys } from './focusRing';

ringForKeys();

const framed = () => 'keys' in document.documentElement.dataset;
const press = (key: string, held: KeyboardEventInit = {}) => (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, ...held }));
const release = (key: string) => (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keyup', { key, bubbles: true }));
const click = (button: HTMLElement) => { button.dispatchEvent(new Event('pointerdown', { bubbles: true })); button.focus(); };

describe('the frame around what has the focus', () => {
  let one: HTMLButtonElement;
  let two: HTMLButtonElement;
  beforeEach(() => {
    [one, two] = ['One', 'Two'].map((text) => Object.assign(document.body.appendChild(document.createElement('button')), { textContent: text }));
  });
  afterEach(() => { click(one); document.body.replaceChildren(); });

  it('is not there after a click, whatever is typed then and wherever the console puts the focus', () => {
    click(one);
    for (const key of ['Meta', 'Shift', 'n', 'Escape']) { press(key); release(key); }
    two.focus();
    expect(framed()).toBe(false);
    press('ArrowDown'); // an arrow that scrolls moves no focus
    release('ArrowDown');
    one.focus();
    expect(framed()).toBe(false);
  });

  it('is there from the first Tab or arrow that moves the focus to the next click', () => {
    for (const key of ['Tab', 'ArrowDown']) {
      click(one);
      press(key);
      two.focus();
      release(key);
      expect(framed(), key).toBe(true);
      press('Enter');
      one.focus();
      expect(framed(), key).toBe(true);
      click(two);
      expect(framed(), key).toBe(false);
    }
  });

  it('is not there when the person comes back from another window or tab', () => {
    click(one);
    press('Tab', { altKey: true });
    window.dispatchEvent(new Event('blur'));
    one.blur();
    one.focus();
    expect(framed()).toBe(false);
  });
});
