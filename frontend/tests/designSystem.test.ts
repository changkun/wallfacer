import { describe, expect, it } from 'vitest';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { PALETTES } from '../src/stores/prefs';

// Regression guard for the console design system
// (specs/shared/console-redesign.md). Five contracts:
//   1. The material is matte: nothing blurs or lets through what lies beneath it, except
//      what floats over the page of a phone, which is glass by styles/glass.css alone.
//   2. Palettes set surfaces, ink, rules, accent and the semantic ramp only.
//      Tint pairs, shadows, terminal and glass tokens derive in tokens.css.
//   3. Every palette keeps meta text readable (ink-3 on bg >= 4.5:1) and body
//      text off glare (bg vs ink >= 12:1) in both themes. The rail,
//      the page and a card are told apart by their ground alone.
//   4. Colors, sizes, weights and movement come from the tokens and are defined
//      once.
//   5. No token and no class is left that nothing uses.
//
// CSS is read from disk (not the DOM) so the assertions stay fast and
// independent of a full render.

const root = process.cwd();
const read = (rel: string) => {
  const abs = resolve(root, rel);
  if (!existsSync(abs)) throw new Error(`${rel} no longer exists; drop it from this guard's list`);
  return readFileSync(abs, 'utf8');
};
function walk(dir: string, ext: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, ext, out);
    else if (p.endsWith(ext)) out.push(p);
  }
  return out;
}
const rel = (abs: string) => abs.slice(root.length + 1);

// ---- color maths -----------------------------------------------------------
function hexToRgb(hex: string): [number, number, number] {
  const h = hex.replace('#', '');
  const n = h.length === 3 ? h.split('').map((c) => c + c).join('') : h;
  return [0, 2, 4].map((i) => parseInt(n.slice(i, i + 2), 16)) as [number, number, number];
}
function luminance(hex: string): number {
  const [r, g, b] = hexToRgb(hex).map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
function contrast(a: string, b: string): number {
  const [l1, l2] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (l1 + 0.05) / (l2 + 0.05);
}

/** How light a color looks, from 0 for black to 100 for white (the L* of CIELAB). */
function lightness(hex: string): number {
  const y = luminance(hex);
  return y > 0.008856 ? 116 * Math.cbrt(y) - 16 : 903.3 * y;
}

// ---- token block parsing ----------------------------------------------------
interface Block { selector: string; tokens: Record<string, string> }
function blocks(css: string): Block[] {
  const out: Block[] = [];
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(css))) {
    // The first block follows the @import line; keep only the selector itself.
    const selector = m[1].replace(/\/\*[\s\S]*?\*\//g, '').split(';').pop()!.trim();
    const body = m[2].replace(/\/\*[\s\S]*?\*\//g, '');
    const tokens: Record<string, string> = {};
    for (const decl of body.split(';')) {
      const i = decl.indexOf(':');
      if (i === -1) continue;
      const k = decl.slice(0, i).trim();
      if (k.startsWith('--')) tokens[k] = decl.slice(i + 1).trim();
    }
    if (Object.keys(tokens).length) out.push({ selector, tokens });
  }
  return out;
}
/** The rules of a stylesheet without comments: what each is on, and what it does. */
const blocksOf = (css: string) => [...css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, on, does]) => ({ on: on!.trim(), does: does! }));
const tokensCss = read('src/styles/tokens.css');
const palettesCss = read('src/styles/palettes.css');
const defaultLight = blocks(tokensCss).find((b) => b.selector.startsWith(':root'))!;
const defaultDark = blocks(tokensCss).find((b) => b.selector === '[data-theme="dark"]')!;
/** What follows from the tokens of a palette, on the page and on every part with a theme of its own. */
const derived = blocks(tokensCss).find((b) => b.tokens['--ok-ink'])!;
if (!defaultLight || !defaultDark) throw new Error('tokens.css default blocks not found');
const inPalettes = blocks(palettesCss);
const paletteBlocks = inPalettes.filter((b) => !b.selector.endsWith('.app-rail'));
/** The ink of the rail on a dark ground, which has the dark theme with more light in its greys. */
const railInk = inPalettes.find((b) => b.selector.endsWith('.app-rail'))!;

// What a palette leaves out is that of the default one in the same theme.
const isDark = (selector: string) => selector.includes('dark');
function resolved(b: Block): Record<string, string> {
  return { ...defaultLight.tokens, ...derived.tokens, ...(isDark(b.selector) ? defaultDark.tokens : {}), ...b.tokens };
}

// ---- 1. material ------------------------------------------------------------
describe('the material', () => {
  const stylesOf = (file: string) => (file.endsWith('.vue') ? read(file).split(/<style[^>]*>/).slice(1).join('\n') : read(file));

  const glass = read('src/styles/glass.css').replace(/\/\*[\s\S]*?\*\//g, '');

  // In a wide window what lies beneath would show through as a blot, and two bars, one below the other, as two grounds.
  it('is glass by one stylesheet alone, and in a wide window by none', () => {
    const blurring = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).filter((f) => stylesOf(f).includes('backdrop-filter'));
    expect(blurring).toEqual(['src/styles/glass.css']);
    // What begins at the edge of the file is under no other condition.
    expect([...new Set([...glass.matchAll(/^([^\s}][^{]*)\{/gm)].map((m) => m[1]!.trim().replace(/ and .*/, '')))]).toEqual(['@media (max-width: 860px)', '@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))']);
    expect(blocksOf(read('src/styles/cover.css')).find((r) => r.on === '.cover')?.does).toContain('background: var(--cover, var(--bg))');
  });

  // Glass is for what steers the page. A card, a row or a message of it is none.
  it('is glass only at the bars, the field to write in and what opens over the page', () => {
    const made = blocksOf(glass).filter(({ does }) => /background: var\(--glass\)/.test(does) && does.includes('blur(')).flatMap(({ on }) => [...on.matchAll(/\.([a-z][\w-]*)/g)].map((m) => m[1]!));
    expect([...new Set(made)].filter((name) => !/^topbar(__|$)/.test(name)).sort()).toEqual(['app-select', 'bottom-bar', 'btn', 'floating', 'foot-place', 'ghost', 'icon-btn', 'prompt-box', 'quiet', 'search-field', 'seg', 'side-filter', 'tabs', 'toast']);
  });

  it('is solid for who asks for that, and in a browser that has no glass', () => {
    const solid = blocks(glass).filter((b) => b.selector === ':root').map((b) => b.tokens);
    expect(solid).toEqual([1, 2].map(() => ({ '--glass': 'var(--bg-card)', '--glass-thick': 'var(--bg-card)' })));
    expect(glass).toContain('(prefers-reduced-transparency: reduce)');
    expect(glass).toContain('(prefers-contrast: more)');
  });

  it('one class is on the bars that a page scrolls beneath and the feet that it ends at', () => {
    const users = walk(resolve(root, 'src'), '.vue').filter((f) => /["' ]cover["' ]/.test(read(rel(f)).match(/<template>[^]*<\/template>/)?.[0] ?? '')).map((f) => f.split('/').at(-1)).sort();
    expect(users).toEqual([
      'BoardColumn.vue', 'BoardLanes.vue', 'BoardList.vue', 'ChatWindow.vue', 'ConversationView.vue',
      'FootPlace.vue', // the foot of a phone
      'OfflineBar.vue', 'PageBar.vue', 'ReadingView.vue',
      'TaskPage.vue', // the tabs, and the field for the message at the end of each
    ]);
  });

  // A control that is reached with the keyboard has the ring of base.css, and a
  // text field a darker line.
  it('the frame of the focus has the color that is there only for keys', () => {
    const others = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].flatMap((file) =>
      [...stylesOf(rel(file)).matchAll(/([^{}]*:focus-(?:visible|within)[^{}]*)\{([^{}]*)\}/g)]
        .filter(([, , does]) => /(outline|box-shadow|border[a-z-]*):[^;]*--accent/.test(does)).map(([, on]) => `${rel(file)} ${on.trim()}`));
    expect(others).toEqual([]);
  });

  it('no focus paints a glow around a control', () => {
    const glows = [...walk('src', '.vue'), ...walk('src', '.css')].filter((f) =>
      [...read(rel(resolve(root, f))).matchAll(/([^{}]+)\{([^{}]*)\}/g)].some(([, on, does]) => on.includes(':focus') && /box-shadow: 0 0 0 [2-9]/.test(does)));
    expect(glows).toEqual([]);
  });
});

// ---- 2. palettes derive -----------------------------------------------------
/** The colors of states, and the wash of those that have one. */
const STATES = ['ok', 'warn', 'run', 'err', 'purple'];
const WASHES: Record<string, string> = { warn: 'amber', err: 'red' };

describe('palettes set only what the system derives from', () => {
  const allowed = /^--(ground-(top|foot)|bg(-deep|-sunk|-elevated|-card|-hover|-active)?|ink(-[234])?|rule(-2)?|accent(-2|-soft|-line|-ring)?)$/;
  it.each(paletteBlocks.map((b) => [b.selector, b] as const))('%s', (_sel, b) => {
    for (const k of Object.keys(b.tokens)) expect(k, `${b.selector} sets ${k}`).toMatch(allowed);
  });

  it('every palette has a light and a dark block', () => {
    const names = new Set(paletteBlocks.map((b) => /data-palette="([a-z]+)"/.exec(b.selector)![1]));
    for (const n of names) {
      expect(paletteBlocks.some((b) => b.selector === `[data-palette="${n}"]`), `${n} light`).toBe(true);
      expect(paletteBlocks.some((b) => b.selector === `[data-palette="${n}"][data-theme="dark"]`), `${n} dark`).toBe(true);
    }
  });

  it('washes and text colors derive from the ramp in the default block', () => {
    for (const [state, tint] of Object.entries(WASHES)) expect(derived.tokens[`--tint-${tint}`]).toContain(`var(--${state})`);
    for (const state of STATES) expect(derived.tokens[`--${state}-ink`]).toContain(`var(--${state})`);
  });
});

// ---- 3. contrast ------------------------------------------------------------
const palettes: Array<[string, Record<string, string>]> = [
  ['default light', resolved(defaultLight)],
  ['default dark', resolved(defaultDark)],
  ...paletteBlocks.map((b) => [b.selector, resolved(b)] as [string, Record<string, string>]),
];

// In both themes what is nearer to the person is lighter: the rail, a side list, the page, a
// card. A step of less than this is seen only by who looks for it.
describe('the rail, the page and a card are told apart at a glance', () => {
  it.each(palettes)('%s', (name, t) => {
    const [rail, list, page, card] = ['--bg-deep', '--bg-sunk', '--bg', '--bg-card'].map((token) => lightness(t[token]));
    // A dark ground with a color of its own is told apart by the color as well.
    expect(page - rail, 'from the rail to the page').toBeGreaterThanOrEqual(hasDarkGround(name) ? 0.5 : 3.4);
    expect(card - page, 'from the page to a card').toBeGreaterThanOrEqual(name.includes('dark') ? 5 : 2);
    if (!hasDarkGround(name)) expect(list, 'a column against the rail').toBeGreaterThanOrEqual(rail);
    expect(page - list, 'from the page to a column').toBeGreaterThanOrEqual(3.4);
  });
});

/** A palette whose window is dark in both themes, by its selector. The default one is named "default". */
const nameOf = (selector: string) => /"([a-z]+)"/.exec(selector)?.[1] ?? PALETTES[0].name;
const hasDarkGround = (selector: string) => !!PALETTES.find((p) => p.name === nameOf(selector))?.darkGround;

it('a card that goes to another list passes below the panel of the open task', () => {
  const layer = (name: string) => Number.parseInt(defaultLight.tokens[name]!, 10);
  expect(layer('--z-moving')).toBeLessThan(layer('--z-panel'));
  expect(read('src/task/open/TaskPlace.vue')).toContain('z-index: var(--z-panel)');
});

it('every palette can be chosen, and the rail knows those with a dark ground', () => {
  const styled = [...new Set(paletteBlocks.map((b) => /"([a-z]+)"/.exec(b.selector)![1]))];
  expect(PALETTES.map((p) => p.name)).toEqual(['graphite', ...styled]);
  expect([...railInk.selector.matchAll(/"([a-z]+)"/g)].map((m) => m[1])).toEqual(PALETTES.filter((p) => p.darkGround).map((p) => p.name));
});

describe('text can be read on every surface of every palette', () => {
  const PAGE = ['--bg', '--bg-card', '--bg-sunk', '--bg-elevated'];

  /** The share in a color-mix() that derives a token: 0.7 for "70%". */
  const share = (t: Record<string, string>, token: string) => Number(/\s(\d+)%/.exec(t[token])![1]) / 100;
  /** `a` laid over `b` with the given share. */
  function mix(a: string, b: string, part: number): string {
    const at = (c: string, i: number) => parseInt(c.slice(i, i + 2), 16);
    return '#' + [1, 3, 5].map((i) => Math.round(at(a, i) * part + at(b, i) * (1 - part)).toString(16).padStart(2, '0')).join('');
  }

  const WINDOW = ['--bg-deep'];
  const on: [string, Record<string, string>, string[]][] = palettes.flatMap(([name, t]) => (hasDarkGround(name)
    ? [[name, t, PAGE], [`${name}, the rail`, { ...resolved(defaultDark), ...railInk.tokens, ...Object.fromEntries(WINDOW.map((k) => [k, t[k]])) }, WINDOW]]
    : [[name, t, [...PAGE, ...WINDOW]]]));

  it.each(on)('%s', (_name, t, surfaces) => {
    const poor: string[] = [];
    const check = (what: string, text: string, ground: string) => {
      const ratio = contrast(text, ground);
      if (ratio < 4.5) poor.push(`${what}: ${ratio.toFixed(2)}`);
    };
    for (const hue of Object.keys(t).filter((k) => /^--hue-\d$/.test(k))) check(`--hue-fg on ${hue}`, t['--hue-fg'], t[hue]);
    for (const s of surfaces) {
      for (const ink of ['--ink', '--ink-2', '--ink-3']) {
        check(`${ink} on ${s}`, t[ink], t[s]);
        // The row that is open or chosen lies on a fill.
        const [, r, g, b, part] = /rgba\((\d+), (\d+), (\d+), ([\d.]+)\)/.exec(t['--bg-active'])!;
        const fill = '#' + [r, g, b].map((v) => Number(v).toString(16).padStart(2, '0')).join('');
        check(`${ink} on --bg-active on ${s}`, t[ink], mix(fill, t[s], Number(part)));
      }
      for (const state of ['accent', ...STATES]) {
        const text = mix(t[`--${state}`], t['--ink'], share(t, `--${state}-ink`));
        check(`--${state}-ink on ${s}`, text, t[s]);
        if (WASHES[state] && !WINDOW.includes(s)) check(`--${state}-ink on its wash on ${s}`, text, mix(t[`--${state}`], t[s], share(t, `--tint-${WASHES[state]}`)));
      }
    }
    check('--gold-fg on --gold', t['--gold-fg'], t['--gold']);
    check('--exchange-fg on --exchange', t['--exchange-fg'], t['--exchange']);
    expect(poor).toEqual([]);
    for (const s of surfaces.filter((s) => s === '--bg' || surfaces === WINDOW)) expect(contrast(t['--ink'], t[s])).toBeGreaterThanOrEqual(10);
  });

  /** `ground` with a translucent token over it. */
  function over(t: Record<string, string>, token: string, ground: string): string {
    const rgba = /rgba\((\d+), (\d+), (\d+), ([\d.]+)\)/.exec(t[token]);
    if (rgba) return mix('#' + rgba.slice(1, 4).map((v) => Number(v).toString(16).padStart(2, '0')).join(''), ground, Number(rgba[4]));
    return t[token].startsWith('color-mix') ? mix(t['--ink'], ground, share(t, token)) : t[token];
  }

  // The blur of glass takes the letters away and leaves the color: at worst that of a button in ink.
  it.each(palettes)('%s, on glass over the lightest and the darkest that a page has', (name, t) => {
    const poor = ['--glass', '--glass-thick'].flatMap((glass) => [name.includes('dark') ? '#000000' : '#ffffff', t['--ink']].flatMap((beneath) =>
      ['--ink', '--ink-2'].map((ink) => [`${ink} on ${glass} over ${beneath}`, contrast(t[ink], over(t, glass, beneath))] as const)));
    expect(poor.filter(([, ratio]) => ratio < 4.5).map(([what, ratio]) => `${what}: ${ratio.toFixed(2)}`)).toEqual([]);
  });

  it.each(palettes)('%s, on what cannot be pressed, which is paler than what can', (_name, t) => {
    const off = mix(t['--ink'], t['--bg'], share(t, '--ink-off'));
    const poor = PAGE.map((s) => [s, contrast(off, t[s])] as const).filter(([, ratio]) => ratio < 4.5).map(([s, ratio]) => `${s}: ${ratio.toFixed(2)}`);
    expect(poor).toEqual([]);
    for (const s of PAGE) expect(contrast(t['--ink-2'], t[s]) / contrast(off, t[s]), `words on ${s}`).toBeGreaterThanOrEqual(1.3);
  });

  // Code, a quote or the output of a command lies on a card, on the page or in a message.
  it.each(palettes)('%s, in a well, which is seen on a card and on the page', (name, t) => {
    const poor: string[] = [];
    for (const s of ['--bg', '--bg-card']) {
      const well = over(t, '--tint-neutral', t[s]);
      expect(Math.abs(lightness(well) - lightness(t[s])), `the well on ${s}`).toBeGreaterThanOrEqual(4);
      if (name.includes('dark')) expect(lightness(well), 'no black patch').toBeGreaterThan(lightness(t[s]));
      for (const ink of ['--ink', '--ink-2', '--ink-3']) if (contrast(t[ink], well) < 4.5) poor.push(`${ink} on ${s}`);
      for (const state of ['accent', ...STATES]) {
        const ratio = contrast(mix(t[`--${state}`], t['--ink'], share(t, `--${state}-ink`)), well);
        if (ratio < 4.5) poor.push(`--${state}-ink on ${s}: ${ratio.toFixed(2)}`);
      }
    }
    expect(poor).toEqual([]);
    expect(contrast(t['--ink'], t['--diagram-box'])).toBeGreaterThanOrEqual(4.5);
    expect(Math.abs(lightness(t['--diagram-box']) - lightness(over(t, '--tint-neutral', t['--bg-card'])))).toBeLessThan(1);
  });

  it.each(palettes)('%s, on the chosen one of a few, which is lighter than its track', (_name, t) => {
    for (const s of ['--bg', '--bg-card', '--bg-sunk']) {
      const track = over(t, '--bg-active', t[s]);
      const chosen = over(t, '--bg-chosen', track);
      expect(lightness(chosen) - lightness(track), s).toBeGreaterThanOrEqual(5);
      expect(contrast(t['--ink'], chosen), s).toBeGreaterThanOrEqual(4.5);
    }
  });
});

// ---- 4. one source -----------------------------------------------------------
describe('what a component may set by itself', () => {
  // `quiet lead` is the one small button with a hairline, so that all of them look the same.
  it('a small button is ink, a hairline or words, by one class each', () => {
    const framed = walk(resolve(root, 'src'), '.vue').map(rel).filter((f) => /\bbtn (sm ghost|ghost sm)\b/.test(read(f)));
    expect(framed).toEqual([]);
  });

  // It stands after the rule for every pointer, so a height of its own would win over that of a phone.
  it('what is higher for a finger is not lower than on a phone', () => {
    const lower = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).filter((file) => {
      const forFingers = read(file).split('@media (pointer: coarse) {').slice(1).map((after) => after.split('\n}')[0]!);
      return forFingers.some((rules) => /(?<!-)\b(min-)?height: \d+px/.test(rules));
    });
    expect(lower).toEqual([]);
  });

  it('a row and a foot fit around what a finger presses in 46px, with their line', () => {
    const css = read('src/styles/primitives.css').replace(/\/\*[\s\S]*?\*\//g, '');
    const height = (selector: string) => {
      const does = new RegExp(`\\n\\${selector} \\{([^}]*)\\}`).exec(css)![1];
      const [, top, , bottom] = /padding: (\d+)px (\d+)px(?: (\d+)px)?;/.exec(does)!;
      return 40 + Number(top) + Number(bottom ?? top) + (/border-(top|bottom): 1px/.test(does) ? 1 : 0);
    };
    expect(['.row', '.card-foot'].map(height)).toEqual([46, 46]);
    // Nothing gives a row more of its own for the control that is in it.
    expect([...css.matchAll(/\.row:has\([^{]*\{/g)].map(([on]) => on)).toEqual([]);
  });

  it('a row to press that is no button is as high as a finger on a phone', () => {
    const pressed = [
      ['steps/StepRow', 'summary.step__line'], ['steps/StepRow', '.step__file'], ['steps/StepChain', 'summary'], ['chat/AnswerView', '.answer__work > summary'],
      ['preview/RunningApp', '.running__address'], ['task/open/RelatedTasks', 'li'], ['task/open/TaskDetails', 'dd :deep(a)'],
    ];
    const low = pressed.filter(([file, on]) =>
      !blocksOf(read(`src/${file}.vue`).split('<style scoped>')[1]!).some((r) => r.on === on && /(min-height|padding|--row): [^;]*var\(--touch\)/.test(r.does)));
    expect(low).toEqual([]);
    // The rows of lists and menus have one look, with the height of a control.
    expect(blocksOf(read('src/styles/primitives.css')).find((r) => r.on === '.list-row')!.does).toContain('min-height: var(--h-control)');
  });

  // On a phone a small control is drawn lower than a finger needs, and is pressed around it too.
  it('buttons, tabs and segments are drawn lower than a finger needs, and pressed 44px high', () => {
    const phone = (css: string) => [...css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/@media \(max-width: 860px\) \{([\s\S]*?\n)\}/g)].map((m) => m[1]!).join('\n');
    const tokens = Object.assign({}, ...blocks(phone(tokensCss)).map((b) => b.tokens)) as Record<string, string>;
    expect([tokens['--h-control-sm'], tokens['--h-button'], tokens['--touch']]).toEqual(['34px', '38px', '44px']);

    const css = read('src/styles/primitives.css').replace(/\/\*[\s\S]*?\*\//g, '');
    const small = ':is(.btn, .tab, .seg-btn)::after';
    const area = css.split('}').find((rule) => rule.includes(small))!;
    expect(area).toContain('height: max(100%, var(--touch))');
    expect(area).toContain('width: max(100% + var(--between, 0px), var(--least, 0px))');
    expect(phone(css).split('}').find((rule) => rule.includes(small))).toContain("content: ''");

    // Drawn as high as that: what sets another height on a phone would bring the blocks back.
    const drawn = ([['primitives.css', '.tab'], ['topbar.css', '.topbar .btn:not(.sm)']] as const).map(([file, on]) =>
      blocksOf(phone(read(`src/styles/${file}`))).find((r) => r.on === on)?.does);
    expect(drawn.map((does) => /(?<!-)height: ([^;]+)/.exec(does ?? '')?.[1])).toEqual(['var(--h-control-sm)', 'var(--h-control-sm)']);
    // A segment and the padding of its track, above and below.
    expect(blocksOf(phone(css)).find((r) => r.on === '.seg .seg-btn.seg-btn')?.does).toContain('height: calc(var(--h-control-sm) - 4px)');
    expect(blocksOf(css).find((r) => r.on === '.seg')?.does).toContain('padding: 2px');

    // A line of tabs that scrolls cuts off what stands out of it.
    expect(blocksOf(read('src/ui/PageTabs.vue').split('<style scoped>')[1]!).find((r) => r.on === '.page-tabs')?.does).toContain('min-height: var(--touch)');
  });

  // The field for a text (ui/markdown) lays out the buttons in it by itself.
  it('no component gives a button a height, a padding or a width in pixels', () => {
    const files = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel);
    const own = files.filter((f) => !/\/primitives\.css$|\/ui\/markdown\//.test(f)).flatMap((file) => {
      const css = file.endsWith('.vue') ? read(file).split(/<style[^>]*>/).slice(1).join('\n') : read(file);
      const isButton = (on: string) => on.replace(/:(not|has)\([^)]*\)/g, '').split(',').some((one) => /\.(icon-)?btn\b[^\s>+~:]*(:(?!:)[^\s>+~]*)?$/.test(one.trim()));
      return blocksOf(css.replace(/@media[^{]*\{/g, ''))
        .filter(({ on, does }) => isButton(on) && /(?<![-\w])((min|max)-)?(height|width|padding[a-z-]*): [^;]*(?<!- )\b[1-9]\d*px/.test(does))
        .map(({ on }) => `${file.split('/').at(-1)} ${on}`);
    });
    expect(own).toEqual([]);
  });

  // What hides its overflow cuts off the part of a "g" that is below a line as high as the letters.
  it('a line grows with the letters of a phone', () => {
    const [wide, phone] = read('src/styles/tokens.css').split('@media (max-width: 860px) {') as [string, string];
    const sizeOf = (css: string, name: string) => Number(new RegExp(`${name}: (\\d+)px`).exec(css)![1]);
    for (const css of [wide, phone]) expect(sizeOf(css, '--head-line')).toBeGreaterThanOrEqual(1.2 * sizeOf(css, '--fs-lg'));
    const looks = blocksOf(read('src/styles/primitives.css'));
    for (const on of ['.btn', '.field']) expect(looks.some((r) => r.on === on && r.does.includes('line-height: calc(var(--fs-base) + 4px)'))).toBe(true);
  });

  it('the number at a page of the folded sidebar ends with its entry, however long it is', () => {
    const number = blocksOf(read('src/styles/rail.css')).find((r) => r.on === '.app-rail--fold .page-sign--count')?.does;
    expect(number).toMatch(/left: 43px;\s*translate: -100%;/);
    const room = blocksOf(read('src/styles/rail.css')).find((r) => r.on === '.app-rail--fold .rail-nav')?.does;
    expect(room, 'the pages do not scroll sideways for it').toMatch(/padding-inline: 6px;/);
  });

  // What a finger presses is higher than the line, and would lie over the line above.
  it('the last run of a routine lies over nothing of its name on a phone', () => {
    const wrapped = read('src/routines/RoutineRow.vue').split('@media (max-width: 720px) {')[1]!;
    const area = blocksOf(wrapped).find((r) => r.on === '.routine__last > a::after')?.does;
    expect(area).toContain('top: 0;');
    expect(area).toContain('transform: translateX(-50%);');
  });

  // The rules that name a token, as "file selector".
  const where = (token: string) => [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).flatMap((file) => {
    const whole = read(file);
    const styles = (file.endsWith('.vue') ? whole.split(/<style[^>]*>/).slice(1).join('\n') : whole).replace(/\/\*[\s\S]*?\*\//g, '');
    return [...styles.matchAll(/([^{}]+)\{([^{}]*)\}/g)].filter(([, , does]) => does.includes(`var(${token})`)).map(([, on]) => `${file.split('/').at(-1)} ${on.trim().replace(/\s+/g, ' ')}`);
  }).sort();

  it('a side list has the ground beside the page, and nothing that lies on a card or in a text', () => {
    const beside = [
      /^(BoardColumn|BoardLanes|FilesList|PageList|PaneRail|SpecList)\.vue /, /^dock\.css /, /^tokens\.css /,
      /^(excalidraw\.css|WeekView\.vue) /, // left as they were
    ];
    expect(where('--bg-sunk').filter((at) => !beside.some((b) => b.test(at)))).toEqual([]);
  });

  it('a column of a board has that ground, so that its edge is seen where it has no card', () => {
    expect(where('--bg-sunk')).toContain('BoardColumn.vue .board-column');
  });

  it('a placeholder and the name of what cannot be pressed are words to be read', () => {
    const words = /placeholder|:disabled|is-disabled|\[aria-disabled/;
    const mark = 'primitives.css .icon-btn:not(.solid):disabled';
    expect(where('--ink-4').filter((at) => words.test(at) && at !== mark)).toEqual([]);
  });

  it('a button that cannot be pressed keeps its look and is paler, and has no fill of its own', () => {
    const looks = rules.filter(({ on, does }) => /\.(btn|icon-btn)\b.*:disabled/.test(on) && !/:not\([^)]*:disabled/.test(on) && /background|color|opacity/.test(does));
    expect(new Set(looks.map(({ at }) => at.split(' ')[0])), 'the rules are in one place').toEqual(new Set(['primitives.css']));
    const grounds = looks.flatMap(({ at, does }) => [...does.matchAll(/background[a-z-]*: ([^;]+)/g)].map(([, ground]) => [at.slice('primitives.css '.length), ground]));
    expect(grounds).toEqual([
      [':is(.btn, .icon-btn):disabled', 'none !important'],
      [':is(.btn:not(.ghost, .quiet, .dashed, .danger), .icon-btn.solid):disabled', 'var(--ink-off) !important'],
      [':is(.prompt-box, .prompt-box__bar) > .btn:disabled', 'none !important'],
    ]);
  });

  it('the monospace font is for what is run, edited or compared, and for no part of the interface', () => {
    expect(where('--font-mono')).toEqual([
      'ActivityTab.vue .activity__raw',
      'AnswerView.vue .answer__why > code',
      'CheckLog.vue .check-log pre',
      'DiffFileView.vue .diff-lines',
      'FollowedOutput.vue .output pre',
      'HookForm.vue .field.mono',
      'LinesField.vue .lines-field > .field',
      'LostComments.vue .lost pre',
      'MergeStop.vue .stop__output pre',
      'OverviewTab.vue .overview__problem',
      'ProblemCard.vue .problem__code',
      'ProgramCommands.vue .programs code',
      'ProgramForm.vue .field.mono',
      'ProgramOffer.vue .offer__row code',
      'ReleaseDialog.vue .release__error pre',
      'RepositoryHooks.vue code',
      'RequirementShown.vue .shown > pre',
      'ShipSettings.vue .ship-command',
      'StepDetail.vue .detail pre',
      'StepDetail.vue .detail__line',
      'StepRow.vue .step__line > code',
      'StoryLine.vue .happened__printed',
      'TaskPrompt.vue .prompt__raw',
      'WorkLine.vue code',
      'WorkspaceHooks.vue .hook.mono, .btn.quiet.hook-offer',
      'base.css code, pre, samp',
      'markdown-field.css .md-code',
      'markdown-field.css .md-field .cm-line.md-block',
      'prose.css .prose-content code',
    ]);
  });

  // Three weights, by role: text, a name or a control, the title of a page.
  // A state changes the fill or the ink of a row; another weight would move its
  // words. The styles of components, without comments, as "file selector".
  const rules = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).filter((f) => !/\/(fonts|tokens)\.css$/.test(f)).flatMap((file) => {
    const whole = read(file);
    const styles = (file.endsWith('.vue') ? whole.split(/<style[^>]*>/).slice(1).join('\n') : whole).replace(/\/\*[\s\S]*?\*\//g, '');
    return [...styles.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, on, does]) => ({ at: `${file.split('/').at(-1)} ${on.trim().replace(/\s+/g, ' ')}`, on, does }));
  });

  it('a weight is one of the three, by its token', () => {
    expect(rules.filter(({ does }) => /font-weight:\s*([5-9]\d\d|bold)|font:\s*([5-9]\d\d|bold)\b/.test(does)).map(({ at }) => at)).toEqual([]);
  });

  it('a text with tables shows at which edge one goes on', () => {
    const texts = walk(resolve(root, 'src'), '.vue').map(rel).filter((f) => /prose-content[^>]*v-html/.test(read(f)));
    expect(texts.length).toBeGreaterThan(3);
    expect(texts.filter((f) => !read(f).includes('useWideTables('))).toEqual([]);
  });

  it('only the title of a page or a dialog is strong, and what is set as prose', () => {
    const strong = where('--fw-strong').filter((at) => !at.startsWith('prose.css'));
    expect(strong).toEqual([
      'BarHeading.vue .bar-heading',
      'CodeToEnter.vue .code-to-enter',
      'ConnectPage.vue h1',
      'EventWindow.vue .event-window__title',
      'FirstRunPage.vue .first-run h1',
      'NameFields.vue .name-fields .name-fields__name',
      'NarrowPage.vue h1',
      'NextSteps.vue h1',
      'OpenNote.vue .note__title',
      'PageFrame.vue .page__title',
      'TaskPage.vue .open-task__name',
      'TaskPage.vue .open-task__top > h2',
      'UnknownPage.vue h1',
      'glass.css .topbar > .topbar__name:not(.topbar__name--large, .topbar__name--tabs)',
      'markdown-field.css .md-h1, .md-h2, .md-h3, .md-h4, .md-h5, .md-h6',
      'markdown-field.css .md-strong',
      'modal.css .dialog-title',
      'syntax.css .hljs-section',
      'topbar.css .topbar__name--large',
    ]);
  });

  it('no state changes the weight of the words', () => {
    const states = /:hover|:focus|\.on\b|\.is-(current|active|selected|open)|\[aria-(current|selected|pressed|expanded)/;
    expect(rules.filter(({ on, does }) => states.test(on) && does.includes('font-weight')).map(({ at }) => at)).toEqual([]);
  });

  it('small text and code are set as the tokens say', () => {
    const spaced = rules.filter(({ does }) => /letter-spacing:(?!\s*(0;|inherit|var\())/.test(does)).map(({ at }) => at);
    expect(spaced, 'only the code to type in at a sign-in is set wide').toEqual(['CodeToEnter.vue .code-to-enter']);
  });

  // Of an em in an em nobody can say the size. What the browser makes of all this is measured on
  // every screen by the rule about sizes in scripts/ui-shots/inspect.mjs.
  it('a size of text is a token, and is no part of another size', () => {
    const TAKEN = /^(inherit|var\((--fs-(xs|sm|base|lg|xl|2xl)|--code)\))$/;
    const sizesOf = (does: string) => [
      ...[...does.matchAll(/(?:^|[\s;])(?:font-size|--code):\s*([^;]+)/g)].map(([, size]) => size.trim()),
      ...[...does.matchAll(/(?:^|[\s;])font:\s*([^;]+)/g)].map(([, font]) => (font.trim() === 'inherit' ? 'inherit' : /var\(--fs-[a-z0-9]+\)|[\d.]+(?:px|r?em|%)/.exec(font)?.[0] ?? font)),
    ];
    const own = rules.flatMap(({ at, does }) => sizesOf(does).filter((size) => !TAKEN.test(size)).map((size) => `${at}: ${size}`));
    expect(own).toEqual(['rail.css .app-rail--fold .page-sign.page-sign--many: 0']);
  });

  it('a script gives a size only to the letter in a mark, to a terminal and to drawings', () => {
    const files = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.ts')].map(rel).filter((f) => !f.endsWith('.test.ts'));
    const sizes = files.flatMap((f) => [...read(f).matchAll(/fontSize\b:?\s*(?!: ')(.{0,18})/g)].filter(([, size]) => !/^'?(var\(--fs-|INSIDE)/.test(size)).map(() => f.split('/').at(-1)));
    expect([...new Set(sizes)].sort()).toEqual(['MarkTile.vue', 'PersonMark.vue', 'TerminalPanel.vue', 'diagrams.ts', 'symbols.ts']);
  });

  // With a width of nothing the bar stayed in the line of the text and under it, so Save of a new note could not be pressed.
  it('the bar of a narrow field has a width of its own, which puts it below the text', () => {
    expect(rules.find(({ at }) => at === 'field-shape.css .md-field--stacked:not(.md-field--bare) > .prompt-box__bar')!.does).toMatch(/flex: 1 1 \d{2,}px;/);
  });

  it('a sheet is not cut at its round corners, where a browser would lose the fade of the field at its foot', () => {
    expect(rules.filter(({ at }) => at === 'AppDialog.vue .is-sheet').map(({ does }) => does).join()).toContain('overflow: visible;');
  });

  it('an entry of the week with one line keeps the beginning of its name, however narrow it is', () => {
    expect(rules.find(({ at }) => at === 'WeekView.vue .week__title--one')!.does).toMatch(/text-overflow: ellipsis;\s+white-space: nowrap;/);
  });

  // Safari writes a … over whole words when a box without a width follows them in a text of so many lines.
  it('no box without a width stands at the end of a text', () => {
    const files = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')];
    const boxes = files.filter((f) => [...readFileSync(f, 'utf8').matchAll(/{([^{}]*)}/g)].some(([, rule]) => /display:\s*inline-(block|flex)/.test(rule) && /(^|[\s;])width:\s*0[;\s]/.test(rule)));
    expect(boxes.map(rel)).toEqual([]);
  });

  it('what is set for a task has rows for a finger, and so has its schedule', () => {
    expect(rules.find(({ at }) => at === 'sheet.css .option')!.does).toContain('min-height: var(--h-control);');
    expect(rules.find(({ at }) => at === 'ScheduleField.vue .schedule-field__ways > button')!.does).toContain('var(--touch)');
  });

  // On a phone a button is twice as high as the line it stands in. A distance of its own from the
  // top put each of them at another height.
  it('the buttons in the head of a dialog are centered on its first line', () => {
    const inHead = rules.filter(({ on }) => /dialog-(head|title)/.test(on));
    const does = (selector: string) => inHead.filter(({ on }) => on.trim() === selector).map((r) => r.does).join(' ');
    expect(does('.dialog-title')).toContain('line-height: var(--head-line)');
    expect(does('.dialog-head__side')).toMatch(/align-items: center;[\s\S]*(?<!-)height: var\(--head-line\)/);
    expect(inHead.filter(({ does: d }) => /margin(-top)?:\s*-/.test(d)).map(({ at }) => at), 'moved by hand').toEqual([]);
  });

  // It is dark in most palettes, also in the light theme, so nothing on a page can lie on it.
  it('only the window has the ground of the window', () => {
    expect(where('--bg-deep').filter((at) => !/^(palettes\.css|AppearanceTab\.vue \.palette__swatch)/.test(at))).toEqual(['AppLayout.vue .app-shell']);
  });

  // What one line is high is a capsule on a phone, by the radius of such a thing. A button is then
  // as round as the field beside it, and in a wide window neither is.
  it('no control is a capsule in a wide window: only switches and bars that measure something are round', () => {
    expect(blocks(tokensCss).map((b) => b.tokens['--r-md']).filter(Boolean)).toEqual(['8px', 'var(--r-pill)']);
    expect(where('--r-pill').filter((at) => !/^(glass|tokens)\.css /.test(at))).toEqual([
      'AppSwitch.vue .app-switch__track',
      'TaskTimeline.vue .timeline__axis',
      'TaskTimeline.vue .timeline__axis > i',
    ]);
  });

  // A component names a movement and how long it takes; both are defined once,
  // and so is what happens where the system asks for less motion.
  it('all movement comes from motion.css and the tokens', () => {
    const files = (what: RegExp) => [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).filter((f) => what.test(read(f)));
    expect(files(/@keyframes/)).toEqual(['src/styles/motion.css']);
    expect(files(/prefers-reduced-motion/)).toEqual(['src/styles/base.css']);
    expect(rules.filter(({ does }) => /transition:[^;]*[\d.]m?s\b/.test(does)).map(({ at }) => at)).toEqual([]);

    const defined = new Set([...read('src/styles/motion.css').matchAll(/@keyframes ([\w-]+)/g)].map((m) => m[1]));
    const sources = [...rules.map(({ does }) => does), read('src/ui/place.ts')];
    const named = new Set(sources.flatMap((text) => [...text.matchAll(/animation:\s*'?([\w-]+)/g)].map((m) => m[1])).filter((n) => n !== 'none'));
    expect([...named].sort()).toEqual([...defined].sort());
  });

  // Color and geometry come from tokens in every stylesheet and component.
  // The files that define them are apart.
  const EXEMPT = /^src\/styles\/(tokens|palettes)\.css$/;
  const styled = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel);
  it.each(styled.filter((f) => !EXEMPT.test(f)))('%s uses tokens only', (file) => {
    const whole = read(file);
    const src = file.endsWith('.vue') ? whole.split(/<style[^>]*>/).slice(1).join('\n') : whole;
    expect(src).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    // 50% is a circle and 0 removes a radius; neither is a rung on the ladder.
    expect(src.replace(/border-radius:\s*(50%|0)(?=[;\s])/g, '')).not.toMatch(/border-radius:\s*\d/);
  });
});

// ---- 5. nothing is left over ------------------------------------------------
describe('the styles hold what is used', () => {
  const code = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.ts')].filter((f) => !f.endsWith('.test.ts')).map((f) => readFileSync(f, 'utf8'));
  const sheets = walk(resolve(root, 'src'), '.css').map((f) => ({ file: rel(f), css: readFileSync(f, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '') }));
  const drawings = walk(resolve(root, 'src'), '.svg').map((f) => readFileSync(f, 'utf8'));
  const ours = [...code, ...drawings, ...sheets.map((s) => s.css)].join('\n');
  const readIn = (text: string) => new Set([...text.matchAll(/var\((--[\w-]+)|['"`](--[\w-]+)['"`]/g)].map((m) => m[1] ?? m[2]));
  const defined = new Set([...read('src/styles/tokens.css').matchAll(/^ {2}(--[\w-]+):/gm)].map((m) => m[1]));

  it('every token is read', () => {
    const used = readIn(ours);
    expect([...defined].filter((t) => !used.has(t))).toEqual([]);
  });

  it('every token that is read exists', () => {
    // Some properties are set where they are used: in a style binding or a rule.
    const known = new Set([...ours.matchAll(/(--[\w-]+)['"`]?\]?\s*:/g)].map((m) => m[1]));
    expect([...readIn(ours)].filter((t) => !known.has(t))).toEqual([]);
  });

  // Classes that other code puts on the page: highlight.js, xterm, CodeMirror
  // and Excalidraw.
  const FOREIGN = /^(hljs|xterm|cm|excalidraw|tc|js)(-|$)|^(class|function|language|inherited)_+$/;
  it.each(sheets.filter((s) => s.file.startsWith('src/styles/')).map((s) => [s.file, s.css]))('%s has no class that nothing wears', (_, css) => {
    const classes = new Set([...css.replace(/url\([^)]*\)/g, '').matchAll(/\.([a-zA-Z][\w-]*)/g)].map((m) => m[1]));
    const worn = (name: string) => {
      const whole = new RegExp(`(?<![\\w-])${name}(?![\\w-])`);
      const stem = name.slice(0, name.lastIndexOf('-') + 1);
      return code.some((text) => whole.test(text) || (stem !== '' && text.includes(`${stem}\${`)));
    };
    expect([...classes].filter((c) => !FOREIGN.test(c) && !worn(c))).toEqual([]);
  });

  // A package from a repository is built on another product's schedule, and an
  // installation fails whenever that repository cannot be reached.
  it('every package comes from the registry', () => {
    const { dependencies, devDependencies } = JSON.parse(read('package.json')) as Record<string, Record<string, string>>;
    const elsewhere = Object.entries({ ...dependencies, ...devDependencies }).filter(([, from]) => /[:/]/.test(from));
    expect(elsewhere).toEqual([]);
  });
});
