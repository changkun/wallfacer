import { describe, expect, it } from 'vitest';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';

// Regression guard for the console design system
// (specs/shared/console-redesign.md). Five contracts:
//   1. The material is matte: no backdrop-filter anywhere in src/styles, and
//      (as surface specs land) in any component style block. `none` is allowed:
//      it is how a shared latere-ui surface's own filter is switched off.
//   2. Palettes set surfaces, ink, rules, accent and the semantic ramp only.
//      Tint pairs, shadows, terminal and glass tokens derive in tokens.css.
//   3. Every palette keeps meta text readable (ink-3 on bg >= 4.5:1) and body
//      text off glare (bg vs ink >= 12:1) in both themes.
//   4. The primitive classes every surface composes from exist.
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
const tokensCss = read('src/styles/tokens.css');
const palettesCss = read('src/styles/palettes.css');
const defaultLight = blocks(tokensCss).find((b) => b.selector.startsWith(':root'))!;
const defaultDark = blocks(tokensCss).find((b) => b.selector === '[data-theme="dark"]')!;
if (!defaultLight || !defaultDark) throw new Error('tokens.css default blocks not found');
const paletteBlocks = blocks(palettesCss);

// A palette block may omit ink (the warm palettes inherit it); resolve against
// the default block for the same theme.
function resolved(b: Block): Record<string, string> {
  const dark = b.selector.includes('data-theme="dark"');
  return { ...defaultLight.tokens, ...(dark ? defaultDark.tokens : {}), ...b.tokens };
}

// ---- 1. matte ---------------------------------------------------------------
describe('material is matte', () => {
  it.each(walk(resolve(root, 'src/styles'), '.css').map(rel))('%s carries no backdrop-filter', (file) => {
    expect(read(file)).not.toMatch(/backdrop-filter\s*:(?!\s*none\b)/);
  });

  // Component style blocks: surface specs turn their files on as they land.
  // Files not yet rebuilt are listed under `pending` so the guard documents
  // what is left rather than passing vacuously.
  const pending: string[] = [];
  const vueFiles = walk(resolve(root, 'src'), '.vue').map(rel);
  it.each(vueFiles.filter((f) => !pending.includes(f)))('%s style block carries no backdrop-filter', (file) => {
    const style = read(file).split(/<style[^>]*>/).slice(1).join('\n');
    expect(style).not.toMatch(/backdrop-filter\s*:(?!\s*none\b)/);
  });

  // A control that is reached with the keyboard has the ring of base.css, and a
  // text field a darker line.
  it('no focus paints a glow around a control', () => {
    const glows = [...walk('src', '.vue'), ...walk('src', '.css')].filter((f) =>
      [...read(rel(resolve(root, f))).matchAll(/([^{}]+)\{([^{}]*)\}/g)].some(([, on, does]) => on.includes(':focus') && /box-shadow: 0 0 0 [2-9]/.test(does)));
    expect(glows).toEqual([]);
  });
  it('the glass runtime is not imported', () => {
    expect(read('src/main.ts')).not.toContain('latere-ui/glass');
    expect(read('src/App.vue')).not.toContain('useLiquidGlass');
  });
});

// ---- 2. palettes derive -----------------------------------------------------
describe('palettes set only what the system derives from', () => {
  const allowed = /^--(bg(-deep|-sunk|-elevated|-card|-hover|-active)?|ink(-[234])?|rule(-2)?|accent(-2|-fg|-soft|-tint|-line|-ring)?|ok|warn|run|err|purple|col-backlog)$/;
  it.each(paletteBlocks.map((b) => [b.selector, b] as const))('%s', (_sel, b) => {
    for (const k of Object.keys(b.tokens)) expect(k, `${b.selector} sets ${k}`).toMatch(allowed);
  });

  it('every palette has a light and a dark block', () => {
    const names = new Set(paletteBlocks.map((b) => /data-palette="([a-z]+)"/.exec(b.selector)![1]));
    for (const n of names) {
      expect(paletteBlocks.some((b) => b.selector === `:root[data-palette="${n}"]`), `${n} light`).toBe(true);
      expect(paletteBlocks.some((b) => b.selector === `[data-palette="${n}"][data-theme="dark"]`), `${n} dark`).toBe(true);
    }
  });

  it('washes and text colors derive from the ramp in the default block', () => {
    for (const [tint, state] of [['green', 'ok'], ['amber', 'warn'], ['blue', 'run'], ['red', 'err'], ['plum', 'purple']]) {
      expect(defaultLight.tokens[`--tint-${tint}`]).toContain(`var(--${state})`);
      expect(defaultLight.tokens[`--${state}-ink`]).toContain(`var(--${state})`);
    }
  });
});

// ---- 3. contrast ------------------------------------------------------------
describe('text can be read on every surface of every palette', () => {
  const palettes: Array<[string, Record<string, string>]> = [
    ['default light', defaultLight.tokens],
    ['default dark', { ...defaultLight.tokens, ...defaultDark.tokens }],
    ...paletteBlocks.map((b) => [b.selector, resolved(b)] as [string, Record<string, string>]),
  ];
  const SURFACES = ['--bg', '--bg-card', '--bg-sunk', '--bg-elevated', '--bg-deep'];
  const WASHES: Record<string, string> = { ok: 'green', warn: 'amber', run: 'blue', err: 'red', purple: 'plum' };

  /** The share in a color-mix() that derives a token: 0.7 for "70%". */
  const share = (t: Record<string, string>, token: string) => Number(/\s(\d+)%/.exec(t[token])![1]) / 100;
  /** `a` laid over `b` with the given share. */
  function mix(a: string, b: string, part: number): string {
    const at = (c: string, i: number) => parseInt(c.slice(i, i + 2), 16);
    return '#' + [1, 3, 5].map((i) => Math.round(at(a, i) * part + at(b, i) * (1 - part)).toString(16).padStart(2, '0')).join('');
  }

  it.each(palettes)('%s', (_name, t) => {
    const poor: string[] = [];
    const check = (what: string, text: string, ground: string) => {
      const ratio = contrast(text, ground);
      if (ratio < 4.5) poor.push(`${what}: ${ratio.toFixed(2)}`);
    };
    check('--accent-fg on --accent', t['--accent-fg'], t['--accent']);
    for (const s of SURFACES) {
      for (const ink of ['--ink', '--ink-2', '--ink-3']) {
        check(`${ink} on ${s}`, t[ink], t[s]);
        // The row that is open or chosen lies on a fill.
        const [, r, g, b, part] = /rgba\((\d+), (\d+), (\d+), ([\d.]+)\)/.exec(t['--bg-active'])!;
        const fill = '#' + [r, g, b].map((v) => Number(v).toString(16).padStart(2, '0')).join('');
        check(`${ink} on --bg-active on ${s}`, t[ink], mix(fill, t[s], Number(part)));
      }
      for (const state of ['accent', ...Object.keys(WASHES)]) {
        const text = mix(t[`--${state}`], t['--ink'], share(t, `--${state}-ink`));
        check(`--${state}-ink on ${s}`, text, t[s]);
        if (WASHES[state] && s !== '--bg-deep') check(`--${state}-ink on its wash on ${s}`, text, mix(t[`--${state}`], t[s], share(t, `--tint-${WASHES[state]}`)));
      }
    }
    expect(poor).toEqual([]);
    expect(contrast(t['--ink'], t['--bg'])).toBeGreaterThanOrEqual(12);
  });
});

// ---- 4. primitives ----------------------------------------------------------
describe('primitives.css defines the shared classes', () => {
  const css = read('src/styles/primitives.css');
  it.each([
    '.btn', '.btn.ghost', '.btn.danger:hover', '.btn.sm', '.btn.pending',
    '.icon-btn', '.icon-btn.danger:hover',
    '.pill', '.pill-neutral', '.pill-ok', '.pill-warn', '.pill-run', '.pill-err', '.pill-pub', '.pill-dot',
    '.card', '.card-pad', '.card-head', '.rows', '.row',
    '.seg', '.seg-btn', '.seg-btn.on',
    '.field', '.eyebrow', '.link', '.tabs', '.tab',
  ])('defines %s', (sel) => {
    const esc = sel.replace(/[.:]/g, (c) => '\\' + c);
    expect(css).toMatch(new RegExp(`(^|[,\\s])${esc}(\\s|,|\\{)`, 'm'));
  });

  // The rules that name a token, as "file selector".
  const where = (token: string) => [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.css')].map(rel).flatMap((file) => {
    const whole = read(file);
    const styles = (file.endsWith('.vue') ? whole.split(/<style[^>]*>/).slice(1).join('\n') : whole).replace(/\/\*[\s\S]*?\*\//g, '');
    return [...styles.matchAll(/([^{}]+)\{([^{}]*)\}/g)].filter(([, , does]) => does.includes(`var(${token})`)).map(([, on]) => `${file.split('/').at(-1)} ${on.trim().replace(/\s+/g, ' ')}`);
  }).sort();

  it('the monospace font is for what is run, edited or compared, and for no part of the interface', () => {
    expect(where('--font-mono')).toEqual([
      'AnswerView.vue .answer__why > code',
      'DiffFileView.vue .diff-lines',
      'OverviewTab.vue .overview__raw, .overview__problem > pre',
      'PullRequest.vue .pull__command > code',
      'StepList.vue .steps__line > code',
      'StepList.vue .steps__step > pre',
      'TranscriptView.vue .transcript__raw',
      'WorkSummary.vue .summary__commands > pre',
      'base.css code, pre, samp',
      'primitives.css .field.mono',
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

  it('only the title of a page or a dialog is strong, and what is set as prose', () => {
    const strong = where('--fw-strong').filter((at) => !at.startsWith('prose.css'));
    expect(strong).toEqual([
      'ChatStart.vue .start__title',
      'DeviceSignInModal.vue .device-code',
      'EmptyBoard.vue .empty-board__title',
      'FirstRunPage.vue .first-run h1, .first-run h2',
      'FleetEditor.vue .fleet-editor > h2, .fleet-editor > h3',
      'FleetView.vue .fleet__name > h2',
      'PageFrame.vue .page__title',
      'PlanPage.vue .plan__none h1',
      'PlanStart.vue h1',
      'UnknownPage.vue h1',
      'brand.css .wallfacer-brand',
      'modal.css .dialog-title',
      'syntax.css .hljs-section',
    ]);
  });

  it('no state changes the weight of the words', () => {
    const states = /:hover|:focus|\.on\b|\.is-(current|active|selected|open)|\[aria-(current|selected|pressed|expanded)/;
    expect(rules.filter(({ on, does }) => states.test(on) && does.includes('font-weight')).map(({ at }) => at)).toEqual([]);
  });

  it('small text and code are set as the tokens say', () => {
    const spaced = rules.filter(({ does }) => /letter-spacing:(?!\s*(0;|inherit|var\())/.test(does)).map(({ at }) => at);
    expect(spaced, 'only the code to type in at a sign-in is set wide').toEqual(['DeviceSignInModal.vue .device-code']);
    const sizes = rules.filter(({ does }) => /font-size:\s*(1[1-57]|12\.5)px/.test(does)).map(({ at }) => at);
    expect(sizes, 'sizes that have a token').toEqual([]);
  });

  it('no control is a capsule: only switches and bars that measure something are round', () => {
    expect(where('--r-pill')).toEqual([
      'AppSwitch.vue .app-switch__track',
      'TaskSide.vue .side__bar',
      'TimelineTab.vue .timeline__axis',
      'TimelineTab.vue .timeline__axis > i',
      'card.css .task-card__budget',
    ]);
  });

  it('the primary button is ink on canvas', () => {
    expect(css).toMatch(/\.btn \{[^}]*background: var\(--ink\);[^}]*color: var\(--bg\);/s);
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

  it('the file editor reads the console theme, not a bundled palette', () => {
    expect(read('src/files/FileEditor.vue')).not.toMatch(/theme-one-dark|oneDark/);
    expect(read('package.json')).not.toContain('@codemirror/theme-one-dark');
  });
});

// ---- 5. nothing is left over ------------------------------------------------
describe('the styles hold what is used', () => {
  const code = [...walk(resolve(root, 'src'), '.vue'), ...walk(resolve(root, 'src'), '.ts')].filter((f) => !f.endsWith('.test.ts')).map((f) => readFileSync(f, 'utf8'));
  const sheets = walk(resolve(root, 'src'), '.css').map((f) => ({ file: rel(f), css: readFileSync(f, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '') }));
  const ours = [...code, ...sheets.map((s) => s.css)].join('\n');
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

  it('the shared package gives the session and nothing that is seen', () => {
    const taken = code.flatMap((text) => [...text.matchAll(/import (?!type)([^;]*?) from 'latere-ui([^']*)'/g)].map((m) => m[1] + m[2]));
    expect(taken).toEqual(['{ createSessionStore }']);
  });
});
