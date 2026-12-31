// What every screen of the console must keep, whatever it shows. The function
// runs inside the page and returns a sentence for each thing that is wrong.
export function inspect({ foreign, ownType }) {
  const found = [];
  const say = (rule, el, more = '') => found.push(`${rule}: ${describe(el)}${more && ` ${more}`}`);

  function describe(el) {
    const text = (el.getAttribute('aria-label') || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 50);
    const mark = [...el.classList].slice(0, 2).map((c) => `.${c}`).join('');
    return `<${el.tagName.toLowerCase()}${mark}>${text && ` “${text}”`}`;
  }
  const style = (el) => getComputedStyle(el);
  const parents = function* (el) { for (let p = el.parentElement; p; p = p.parentElement) yield p; };
  /** The part of an element that its scrolling and cutting parents let through. */
  function shown(el) {
    let { left, top, right, bottom } = el.getBoundingClientRect();
    const cut = (r) => { left = Math.max(left, r.left); top = Math.max(top, r.top); right = Math.min(right, r.right); bottom = Math.min(bottom, r.bottom); };
    for (const p of parents(el)) if (style(p).overflow !== 'visible') cut(p.getBoundingClientRect());
    cut({ left: 0, top: 0, right: innerWidth, bottom: innerHeight });
    return right - left > 1 && bottom - top > 1 ? { left, top, right, bottom } : null;
  }
  /** From where to where the panes let through in which an element is scrolled. */
  function windowOf(el) {
    const panes = [...parents(el)].filter((p) => /auto|scroll/.test(style(p).overflowY)).map((p) => p.getBoundingClientRect());
    return { top: Math.max(0, ...panes.map((r) => r.top)), bottom: Math.min(innerHeight, ...panes.map((r) => r.bottom)) };
  }
  /** Whether an element begins below the edge of a box that cuts it off, and no scrolling brings it back. */
  function lost(el, { top }) {
    for (const p of parents(el)) {
      if (style(p).clipPath === 'inset(50%)') return false; // it is only heard
      if (/auto|scroll/.test(style(p).overflowY)) return false;
      if (style(p).overflowY !== 'visible' && top >= p.getBoundingClientRect().bottom) return true;
    }
    return false;
  }
  /** Whether a pane around an element can be scrolled so far that the bar or the edge over it no longer covers it. */
  function comesOut(el, bar) {
    const it = el.getBoundingClientRect(), over = bar.getBoundingClientRect();
    const beside = bar.matches('.pane-edge:not(.pane-edge--flat)');
    return [...parents(el)].some((p) => (beside
      ? /auto|scroll/.test(style(p).overflowX) && (p.scrollLeft + 1 >= over.right - it.left || p.scrollWidth - p.clientWidth - p.scrollLeft + 1 >= it.right - over.left)
      : /auto|scroll/.test(style(p).overflowY) && (p.scrollTop + 1 >= over.bottom - it.top || p.scrollHeight - p.clientHeight - p.scrollTop + 1 >= it.bottom - over.top)));
  }
  const visible = (el) => el.checkVisibility({ opacityProperty: true, visibilityProperty: true }) && el.getBoundingClientRect().width > 0;
  const outside = (el) => !foreign || !el.closest(foreign);

  const canvas = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d', { willReadFrequently: true });
  const rgba = (color) => {
    canvas.clearRect(0, 0, 1, 1);
    canvas.fillStyle = color;
    canvas.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = canvas.getImageData(0, 0, 1, 1).data;
    return [r, g, b, a / 255];
  };

  // A dialog takes all presses, so only what is on top of the page counts. The parts of a
  // foreign editor call themselves dialogs also where they are beside its text.
  const dialogs = [...document.querySelectorAll('[aria-modal="true"]')].filter((el) => visible(el) && outside(el));
  const top = dialogs.at(-1) ?? document.body;
  const all = [...top.querySelectorAll('*')].filter((el) => visible(el) && outside(el));

  for (const other of dialogs) if (!top.contains(other) && !other.contains(top)) say('two dialogs are seen at once', other);

  // 1. The page never scrolls sideways.
  for (const el of [document.documentElement, document.querySelector('#app')]) {
    const wide = (el?.scrollWidth ?? 0) - innerWidth;
    if (wide > 1) say('the page is wider than the window', el, `(${wide}px)`);
  }

  //    Nor does a list or a menu by the few pixels that its content is too wide.
  //    A table is as wide as its text wants, and code as its longest line.
  for (const el of all.filter((e) => !e.matches('table, .cm-scroller'))) {
    const over = el.scrollWidth - el.clientWidth;
    if (/auto|scroll/.test(style(el).overflowX) && over > 1 && over < 24 && el.clientWidth > 1) say('the content is a little too wide', el, `(${over}px)`);
    if (el.querySelector('main') && over > 1) say('a page scrolls sideways', el, `(${over}px)`);
  }

  //    A row that scrolls without a bar fades where it goes on. A name that is cut off tells nobody that there is more.
  for (const el of all.filter((e) => style(e).scrollbarWidth === 'none' && /auto|scroll/.test(style(e).overflowX) && e.clientWidth > 1)) {
    if (el.scrollWidth - el.clientWidth > 1 && !el.dataset.goesOn) say('a row is cut off at its edge', el);
  }

  // 2. A control has a name, can be reached, lies inside the window, and nothing covers it but
  //    what floats over the page: a menu, a window, the open navigation, or what has a shadow
  //    of its own such as the open event over the week. A bar
  //    that stays in view lies over the lines that were scrolled beneath it,
  //    until they are scrolled back.
  const CONTROL = 'a[href], button, input:not([type=hidden]), select, textarea, [role=button], [role=tab], [role=option], [role=menuitem], [role=switch], [role=combobox], [role=textbox]';
  for (const el of all.filter((e) => e.matches(CONTROL))) {
    const label = el.labels?.[0]?.textContent ?? '';
    const by = (el.getAttribute('aria-labelledby') ?? '').split(/\s+/).map((id) => document.getElementById(id)?.textContent ?? '').join('');
    const name = [el.getAttribute('aria-label'), by, label, el.textContent, el.title, el.placeholder, el.querySelector('img')?.alt].find((t) => t?.trim());
    if (!name) say('a control without a name', el, el.outerHTML.slice(0, 120));
    // The line around it does not make room for its padding, which lies over what is above and below.
    if (style(el).display === 'inline' && parseFloat(style(el).paddingTop) >= 4) say('a control in a line has padding', el);
    const real = el.getBoundingClientRect();
    if (lost(el, real)) say('a control lies below the edge of a box that does not scroll', el);
    const box = shown(el);
    if (!box || style(el).pointerEvents === 'none') continue;
    const scrolls = [...parents(el)].some((p) => /auto|scroll/.test(style(p).overflowX) && p.scrollWidth > p.clientWidth + 1);
    if (!scrolls && real.right > innerWidth + 1) say('a control leaves the window', el, `by ${Math.round(real.right - innerWidth)}px`);
    const x = (box.left + box.right) / 2, y = (box.top + box.bottom) / 2;
    const hit = document.elementFromPoint(x, y);
    const floats = hit && [hit, ...parents(hit)].some((p) => (style(p).position === 'fixed' || (style(p).position === 'absolute' && style(p).zIndex > 0 && style(p).boxShadow !== 'none')) && !p.contains(el));
    const bar = hit && [hit, ...parents(hit)].find((p) => (p.matches('.cover, .at-bottom, .pane-edge') || style(p).position === 'sticky') && !p.contains(el));
    if (hit && !floats && !(bar && comesOut(el, bar)) && !el.contains(hit) && !hit.contains(el) && !el.labels?.[0]?.contains(hit) && !hit.closest('label')?.contains(el)) {
      say('a control is covered', el, `by ${describe(hit)}`);
    }
  }

  //    A row with one line of text is no higher than what a finger needs.
  for (const row of all.filter((e) => e.matches('.row, .line, .app-panel li, [role=menuitem]') && shown(e))) {
    const range = document.createRange(); range.selectNodeContents(row);
    const lines = [...range.getClientRects()].filter((r) => r.height > 0 && r.height < 30);
    const oneLine = lines.length && Math.max(...lines.map((r) => r.top)) < Math.min(...lines.map((r) => r.bottom));
    const least = row.querySelector('.btn:not(.quiet, .sm), .field, .app-select:not(.app-select--inline)') ? 40 + 14 : 40 + 6;
    const parts = [...row.children].filter(visible).map((e) => e.getBoundingClientRect());
    const stacked = parts.some((r) => r.top >= Math.min(...parts.map((p) => p.bottom)));
    if (oneLine && !stacked && !row.matches('.row-stacks') && !row.querySelector('textarea') && row.getBoundingClientRect().height > least + 2) say('a row is higher than its line needs', row);
  }

  //    On a phone the name in a line of work has the line for itself, on two lines if it needs them,
  //    and the names of a list begin below each other.
  if (matchMedia('(max-width: 768px)').matches) {
    for (const line of all.filter((e) => e.matches('.line') && shown(e))) {
      const name = line.querySelector('.line__name').getBoundingClientRect(), facts = line.querySelector('.line__beside')?.getBoundingClientRect();
      if (facts && facts.top < name.bottom - 1) say('what stands beside a name takes its room', line);
      const first = line.parentElement.querySelector('.line__name').getBoundingClientRect();
      if (Math.abs(first.left - name.left) > 0.5) say('the names of a list do not begin below each other', line, `(${(name.left - first.left).toFixed(1)}px)`);
    }
  }

  //    A button is a lying shape: its words have more room beside them than above, and are in
  //    its middle. One that is only as wide as its words and as high as a finger is a block.
  //    An entry of the week is as high as its time is long.
  for (const button of all.filter((e) => e.matches('button, a, [role=button]') && !e.matches('[role^=menuitem], [role=option], .row, .week__entry') && shown(e))) {
    const { height, width, top: from, left, right } = button.getBoundingClientRect();
    const s = style(button);
    const drawn = rgba(s.backgroundColor)[3] > 0 || (parseFloat(s.borderTopWidth) > 0 && rgba(s.borderTopColor)[3] > 0);
    const words = document.createTreeWalker(button, NodeFilter.SHOW_TEXT, (n) => (n.data.trim().length > 2 && visible(n.parentElement) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP));
    const range = document.createRange();
    const lines = [];
    while (words.nextNode()) {
      range.selectNodeContents(words.currentNode);
      // What the end of a line cuts off is not seen.
      const from = words.currentNode.parentElement.closest('button, a, [role=button], span, code');
      const edge = from !== button && style(from).overflowX === 'hidden' ? from.getBoundingClientRect().right : Infinity;
      lines.push(...[...range.getClientRects()].filter((r) => r.left < edge).map((r) => new DOMRect(r.left, r.top, Math.min(r.right, edge) - r.left, r.height)));
    }
    if (!drawn || !lines.length || height > 48 || width > 320 || Math.max(...lines.map((r) => r.top)) >= Math.min(...lines.map((r) => r.bottom))) continue;
    const content = [...lines, ...[...button.querySelectorAll('svg, img')].filter(visible).map((e) => e.getBoundingClientRect())];
    const above = (height - Math.max(...lines.map((r) => r.height))) / 2;
    const beside = Math.min(Math.min(...content.map((r) => r.left)) - left, right - Math.max(...content.map((r) => r.right)));
    if (beside + 0.5 < above) say('a button is a block: more room above its words than beside them', button, `(${above.toFixed(1)}px and ${beside.toFixed(1)}px)`);
    const off = (lines[0].top + lines[0].bottom) / 2 - (from + height / 2);
    if (Math.abs(off) > 1.5) say('the words of a button are not in its middle', button, `(${off.toFixed(1)}px)`);
  }

  //    The words of a button lie on no other words. A press still reaches the button, so nothing
  //    else tells. What floats over the page, and a bar over the lines beneath it, may.
  const floating = (el) => [el, ...parents(el)].some((p) => p.matches('.cover, .at-bottom, .pane-edge') || /fixed|sticky/.test(style(p).position) || (style(p).position === 'absolute' && style(p).zIndex > 0));
  /** The lines of the words that an element has itself, as far as they are seen. */
  function linesOf(el) {
    const box = shown(el);
    if (!box) return [];
    return [...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE && n.data.trim()).flatMap((n) => {
      const range = document.createRange(); range.selectNodeContents(n);
      // What is cut off with … goes on behind the edge.
      return [...range.getClientRects()].map((r) => ({ left: Math.max(r.left, box.left), right: Math.min(r.right, box.right), top: Math.max(r.top, box.top), bottom: Math.min(r.bottom, box.bottom) }));
    });
  }
  const written = all.filter((el) => !el.closest('svg, .cm-editor, .excalidraw, .xterm') && !floating(el)).map((el) => ({ el, lines: linesOf(el) })).filter((w) => w.lines.length);
  for (const { el, lines } of written) {
    const button = el.closest('button, .btn');
    if (!button) continue;
    const below = written.find((w) => !button.contains(w.el) && !w.el.contains(button) && w.lines.some((a) => lines.some((b) => Math.min(a.right, b.right) - Math.max(a.left, b.left) > 2 && Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 4)));
    if (below) say('the words of a button lie on other words', button, `(those of ${describe(below.el)})`);
  }

  //    A button of words alone stands on the edge of what is above and below it with its words, and
  //    not with its own edge, which nobody sees.
  const isDrawn = (el) => { const s = style(el); return rgba(s.backgroundColor)[3] > 0 || (parseFloat(s.borderTopWidth) > 0 && rgba(s.borderTopColor)[3] > 0); };
  for (const button of all.filter((e) => e.matches('.btn') && shown(e) && !isDrawn(e))) {
    const box = button.getBoundingClientRect();
    const inside = document.createRange(); inside.selectNodeContents(button);
    const words = inside.getBoundingClientRect();
    const around = button.parentElement?.parentElement;
    if (!around || box.width > around.getBoundingClientRect().width - 40) continue;
    const edges = [];
    for (const el of around.querySelectorAll('*')) {
      if (button.contains(el) || el.contains(button) || !visible(el) || !shown(el)) continue;
      const own = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent.trim());
      const drawn = isDrawn(el) && !el.matches('.btn.quiet:not(.lead)'); // one of words has a ground only while it has the focus
      if (!own && !drawn && !el.matches('svg')) continue;
      const range = document.createRange(); range.selectNodeContents(el);
      const r = own && !drawn ? range.getBoundingClientRect() : el.getBoundingClientRect();
      if (r.bottom <= box.top + 2 ? box.top - r.bottom < 60 : r.top >= box.bottom - 2 && r.top - box.bottom < 60) edges.push(r);
    }
    const at = (side, x) => edges.some((r) => Math.abs(r[side] - x) <= 1);
    // One that stands right at one side can end at the other where some word happens to end.
    if (at('left', words.left) || at('right', words.right)) continue;
    // One in the middle stands on no edge, though some mark can happen to begin where it does.
    const middle = (r) => (r.left + r.right) / 2;
    if (Math.abs(middle(box) - middle(around.getBoundingClientRect())) <= 1) continue;
    // What opens a group stands as the heads of the other groups do.
    if (button.matches('[aria-expanded]') && all.some((e) => e.matches('header svg') && shown(e) && Math.abs(e.getBoundingClientRect().left - words.left) <= 1)) continue;
    // One of several beside each other stands on no edge but at the end of their line.
    const beside = [...button.parentElement.children].filter((e) => e !== button && visible(e)).map((e) => e.getBoundingClientRect()).filter((r) => r.top < box.bottom && r.bottom > box.top);
    // The last of a line that begins at the left ends anywhere.
    const goesOn = beside.length > 0 && around.getBoundingClientRect().right - box.right > 40;
    const isLast = { left: !beside.some((r) => r.right <= box.left + 1), right: !goesOn && !beside.some((r) => r.left >= box.right - 1) };
    for (const side of ['left', 'right']) {
      if (isLast[side] && at(side, box[side])) say(`the words of a button do not stand on the ${side} edge of what is around them`, button, `(${Math.abs(box[side] - words[side]).toFixed(0)}px)`);
    }
  }

  //    A small picture is on the middle of the words beside it, or of their first line.
  for (const picture of all.filter((e) => e.matches('svg, img') && shown(e) && !e.closest('.cm-editor, .excalidraw, .mermaid-diagram'))) {
    const mark = [picture, ...parents(picture)].find((e) => e.nextSibling && [...e.parentElement.childNodes].some((n) => n !== e && n.textContent.trim()));
    const box = mark?.getBoundingClientRect();
    if (!box || box.height > 28 || box.width > 28) continue;
    let next = mark.nextSibling;
    while (next && !next.textContent.trim()) next = next.nextSibling;
    if (!next || (next.nodeType === Node.ELEMENT_NODE && !visible(next))) continue;
    const range = document.createRange(); range.selectNodeContents(next);
    // The lines that a text of two lines leaves out are there, below its end.
    const end = next.nodeType === Node.ELEMENT_NODE && style(next).overflowY !== 'visible' ? next.getBoundingClientRect().bottom : Infinity;
    const lines = [...range.getClientRects()].filter((r) => r.width > 0 && r.height > 0 && r.height < 30 && r.top < end - 2);
    const [line] = lines;
    if (!line || line.left < box.right - 1 || line.left > box.right + 14) continue;
    const middle = (from, to) => (box.top + box.bottom) / 2 - (from + to) / 2;
    const [ofFirst, ofAll] = [middle(line.top, line.bottom), middle(Math.min(...lines.map((r) => r.top)), Math.max(...lines.map((r) => r.bottom)))];
    const off = Math.abs(ofAll) < Math.abs(ofFirst) ? ofAll : ofFirst;
    if (Math.abs(off) > 1.6 && Math.abs(off) < 12) say('a picture is not on the middle of the words beside it', next.nodeType === Node.ELEMENT_NODE ? next : mark.parentElement, `(${off.toFixed(1)}px)`);
  }

  //    What is said about a control has room: it does not hang out of its row, over the next one.
  for (const said of all.filter((e) => e.matches('[role=alert]') && shown(e))) {
    const end = said.getBoundingClientRect().bottom;
    const row = [...parents(said)].find((p) => /^(LI|TR)$/.test(p.tagName) || p.matches('[role=treeitem], [role=row], [role=listitem], [class*=row]'));
    if (row && end > row.getBoundingClientRect().bottom + 2) say('a message hangs out of its row', said);
  }

  //    What a page ends at stays where it is: it is in no pane that scrolls.
  for (const foot of all.filter((e) => e.matches('.cover--foot') && shown(e))) {
    const pane = [...parents(foot)].find((p) => /auto|scroll/.test(style(p).overflowY) && p.scrollHeight > p.clientHeight + 1);
    if (pane && style(foot).position !== 'fixed') say('a foot scrolls with its page', foot, `(in ${describe(pane)})`);
  }

  //    The days below a chart do not run into each other.
  for (const days of all.filter((e) => e.matches('.chart-days') && shown(e))) {
    const words = [...days.children].filter((e) => e.textContent.trim()).map((e) => { const range = document.createRange(); range.selectNodeContents(e); return range.getBoundingClientRect(); });
    for (const [i, r] of words.entries()) if (words[i + 1]?.left < r.right + 4) say('two days below a chart run into each other', days, `(${(words[i + 1].left - r.right).toFixed(1)}px)`);
  }

  //    The mark of a column or of a lane is as far from the side of its ground as from its top. On a
  //    phone the column has no ground, and the mark stands on the edge of the cards below it, or above
  //    the signs of its lines. The marks over lanes stand above those of the lanes.
  const markOf = (el) => el?.querySelector('svg')?.getBoundingClientRect();
  for (const head of all.filter((e) => e.matches('.board-column__head, .lane__head, .lanes__head') && shown(e))) {
    const mark = markOf(head), box = head.closest('.board-column, .lane'), ground = box?.getBoundingClientRect();
    // The heads of lanes stay where they are when the lanes are moved aside.
    if (!mark || head.closest('.lanes')?.scrollLeft) continue;
    let off = 0;
    if (head.matches('.lanes__head')) off = head.previousElementSibling ? 0 : mark.left - (markOf(all.find((e) => e.matches('.lane__head') && shown(e))) ?? mark).left;
    else if (box.matches('.board-column--part')) off = mark.left - (box.querySelector('.line__sign, [data-task]:not(.line)')?.getBoundingClientRect() ?? mark).left;
    else off = (mark.left - ground.left) - (mark.top - ground.top);
    if (Math.abs(off) > 1.5) say('the mark of a column is not where it belongs', head, `(${off.toFixed(1)}px)`);
  }

  //    What lights up under the pointer keeps clear of the edge of a round box around it, or is
  //    as far from all of its sides; of what has a frame below it; and of the row beside it.
  const round = (el) => parseFloat(style(el).borderTopLeftRadius);
  const hasGround = (el) => rgba(style(el).backgroundColor)[3] > 0 || (parseFloat(style(el).borderLeftWidth) > 0 && rgba(style(el).borderLeftColor)[3] > 0);
  // A finger has no pointer: on a phone nothing lights up.
  for (const el of all.filter((e) => innerWidth > 860 && e.matches('a, button, .clickable') && !e.matches('[role=tab], .seg-btn') && round(e) >= 4 && shown(e))) {
    const r = el.getBoundingClientRect();
    const box = [...parents(el)].find((p) => round(p) >= 10 && hasGround(p) && p.getBoundingClientRect().width > r.width + 1);
    const b = box?.getBoundingClientRect();
    const line = box ? parseFloat(style(box).borderLeftWidth) : 0;
    const beside = box ? Math.min(r.left - b.left, b.right - r.right) - line : Infinity;
    if (beside > -12 && beside < 3.5 && Math.min(r.top - b.top, b.bottom - r.bottom) - line > beside + 2) say('what lights up is too near to the edge of its box', el, `(${beside.toFixed(1)}px in ${describe(box)})`);
  }
  // What floats lies over anything.
  const layer = (el) => [el, ...parents(el)].find((p) => /fixed|absolute/.test(style(p).position));
  const rows = all.filter((e) => style(e).cursor === 'pointer' && e.matches('.list-row, .page-list__name, .nav-btn, .chain__row, .next__row, .ship-row, .file-row, .contents button, .search-list__row, [role^=menuitem], [role=option]') && round(e) > 0 && shown(e));
  for (const [i, row] of rows.entries()) {
    const r = row.getBoundingClientRect(), next = rows[i + 1]?.getBoundingClientRect();
    if (next && round(rows[i + 1]) > 0 && Math.abs(next.left - r.left) < 1 && Math.abs(next.top - r.bottom) < 1) say('the grounds of two rows touch', row);
    const framed = all.find((e) => { const q = shown(e), { top } = e.getBoundingClientRect(); return q && !row.contains(e) && !e.contains(row) && !rows.includes(e) && layer(e) === layer(row) && round(e) >= 6 && parseFloat(style(e).borderTopWidth) > 0 && q.right - q.left > 200 && q.left < r.right && q.right > r.left && Math.abs(top - r.bottom) < 3; });
    if (framed) say('the ground of a row touches what is below it', row, `(${describe(framed)})`);
  }

  //    Steps that stand below each other at the end of their rows have one width.
  for (const list of all.filter((e) => e.matches('.even-steps, .list-cards'))) {
    const steps = [...list.querySelectorAll('.btn:is(.sm, .lead, .merges)')].filter((e) => shown(e) && e.closest('.even-steps, .list-cards') === list);
    const wide = Math.min(...steps.map((e) => e.getBoundingClientRect().width));
    for (const step of steps) if (step.getBoundingClientRect().width > wide + 1) say('a step is wider than those above and below it', step, `(${Math.round(step.getBoundingClientRect().width)}px, others ${Math.round(wide)}px)`);
  }

  //    A line of a diff that is new or gone has its color, also where that is all of the file.
  for (const line of all.filter((e) => e.matches('.diff-line:is(.is-add, .is-del)'))) if (!rgba(style(line).backgroundColor)[3]) { say('a changed line has no color', line); break; }

  //    The icon in a field is seen.
  for (const icon of all.filter((e) => e.matches('.field-wrap > svg') && shown(e))) {
    const box = icon.getBoundingClientRect();
    icon.style.pointerEvents = 'auto';
    if (document.elementFromPoint((box.left + box.right) / 2, (box.top + box.bottom) / 2)?.closest('.field-wrap > *') !== icon) say('a field lies over its icon', icon.parentElement);
    icon.style.pointerEvents = '';
  }

  //    A notice comes by itself, so it never lies over a text that a person writes.
  for (const field of all.filter((e) => e.matches('textarea, [role=textbox]'))) {
    const box = shown(field);
    const over = box && [...document.querySelectorAll('[data-toast]')].map((n) => n.getBoundingClientRect())
      .some((n) => n.left < box.right && n.right > box.left && n.top < box.bottom && n.bottom > box.top);
    if (over) say('a notice lies over a text field', field);
  }

  //    Boxes that fill a page side by side are as far from its edges as from each other.
  for (const row of all.filter((el) => /grid|flex/.test(style(el).display) && !/hidden/.test(style(el).overflowX) && el.closest('main, .open-task'))) {
    const pane = row.closest('main, .open-task').getBoundingClientRect();
    const boxes = [...row.children].filter((el) => visible(el) && !el.matches('button, a, input') && (rgba(style(el).backgroundColor)[3] > 0 || parseFloat(style(el).borderLeftWidth) > 0)).map((el) => el.getBoundingClientRect());
    const beside = boxes.filter((b) => b.width > 90 && Math.abs(b.top - boxes[0].top) < 2);
    if (beside.length < 2) continue;
    const left = beside[0].left - pane.left, right = pane.right - beside.at(-1).right;
    if ([left, right].some((d) => d < 0 || d > 24)) continue; // a text of its own width stands in the middle, and what is wider is scrolled
    const between = beside.slice(1).map((b, i) => b.left - beside[i].right);
    if ([right, ...between].some((d) => Math.abs(d - left) > 1)) say('boxes side by side have unequal distances', row, `(${[left, ...between, right].map(Math.round).join(', ')}px)`);
  }

  // 3. Text can be read against what is behind it, and what is cut off can be
  //    read in full somewhere.
  const over = ([r, g, b, a], [R, G, B]) => [r * a + R * (1 - a), g * a + G * (1 - a), b * a + B * (1 - a), 1];
  const light = ([r, g, b]) => [r, g, b].map((c) => c / 255).map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
    .reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0);
  function behind(el) {
    const layers = [];
    for (const p of [el, ...parents(el)]) {
      if (style(p).backgroundImage !== 'none') return null;
      const c = rgba(style(p).backgroundColor);
      if (c[3] > 0) layers.push(c);
      if (c[3] === 1) break;
    }
    return layers.reverse().reduce((under, c) => over(c, under), [255, 255, 255, 1]);
  }
  const seen = new Set();
  for (const el of all) {
    const text = [...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.data).join('').trim();
    if (!text || !shown(el) || el.closest('svg, [aria-hidden="true"], :disabled, [aria-disabled="true"], .shiki, .hljs')) continue;
    const s = style(el);
    const ground = behind(el);
    if (ground) {
      const faint = [el, ...parents(el)].reduce((o, p) => o * Number(style(p).opacity), 1);
      const ink = rgba(s.color);
      const [a, b] = [light(over([ink[0], ink[1], ink[2], ink[3] * faint], ground)), light(ground)].sort((x, y) => y - x);
      const ratio = (a + 0.05) / (b + 0.05);
      const size = parseFloat(s.fontSize);
      const need = size >= 24 || (size >= 18.6 && Number(s.fontWeight) >= 700) ? 3 : 4.5;
      const key = `${s.color} ${ground.map(Math.round)}`;
      if (ratio < need - 0.02 && !seen.has(key)) { seen.add(key); say('text is too faint', el, `(${ratio.toFixed(1)}:1, wants ${need}:1)`); }
    }
    if (/hidden|clip/.test(s.overflowX) && el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 1) {
      const full = [el, ...parents(el)].some((p) => p.title || p.getAttribute('aria-label')) || el.querySelector('[title]');
      if (!full) say('text is cut off and nothing shows the rest', el, `(${el.scrollWidth - el.clientWidth}px missing)`);
    }
    // What hides its overflow also hides the part of a "g" that is below a line that is as high as the letters.
    if (/hidden|clip/.test(s.overflowY) && parseFloat(s.lineHeight) < parseFloat(s.fontSize) * 1.2) say('letters are cut off below the line', el, `(line of ${s.lineHeight} for letters of ${s.fontSize})`);
  }

  // 4. A pull beyond the end moves only the pane under the pointer.
  if (style(document.documentElement).overflowY !== 'hidden') found.push('the window itself can be scrolled');
  if (document.documentElement.scrollHeight > window.innerHeight + 1) found.push(`the page is ${document.documentElement.scrollHeight - window.innerHeight}px longer than the window, and nothing scrolls it`);
  const scrolls = (el) => /auto|scroll/.test(style(el).overflowY);
  for (const el of [...document.body.querySelectorAll('*')].filter((e) => visible(e) && outside(e) && scrolls(e))) {
    if (![...parents(el)].some(scrolls) && style(el).overscrollBehaviorY !== 'contain') say('a pane passes its elastic scrolling on', el);
  }

  // 5. Glass is for what floats over the page of a phone, and no piece of it is in another one.
  const isGlass = (el, part) => !['none', '', undefined].includes(getComputedStyle(el, part).backdropFilter);
  const onPhone = matchMedia('(max-width: 860px)').matches;
  for (const el of all) {
    if (!onPhone && [null, '::before', '::after'].some((part) => isGlass(el, part))) say('an element blurs what is behind it', el);
    if (onPhone && isGlass(el) && [...parents(el)].some((p) => isGlass(p))) say('a piece of glass is in another one', el);
    // What floats at the top has one height, and what has no word is round.
    if (onPhone && isGlass(el) && el.closest('.topbar')) {
      const { left, right, width, height } = el.getBoundingClientRect();
      if (left < 15.5 || right > innerWidth - 15.5) say('a piece of glass at the top is beyond the edge of the page', el);
      if (Math.abs(height - 44) > 0.5) say(`a piece of glass at the top is ${Math.round(height)}px high`, el);
      if (width < 43.5) say(`a piece of glass at the top is ${Math.round(width)}px wide`, el);
    }
  }

  //    The frame around what has the focus is for keys, and nothing cuts it off.
  for (const el of [...document.querySelectorAll('*')].filter((e) => visible(e) && outside(e) && style(e).outlineStyle === 'solid' && rgba(style(e).outlineColor)[3] > 0)) {
    if (!('keys' in document.documentElement.dataset)) say('a frame is around a control that no key has gone to', el);
    const reach = parseFloat(style(el).outlineOffset) + parseFloat(style(el).outlineWidth);
    const { left, right, top: upper, bottom } = el.getBoundingClientRect();
    const cuts = [...parents(el)].filter((p) => style(p).overflow !== 'visible').map((p) => p.getBoundingClientRect())
      .some((p) => p.left > left - reach + 0.5 || p.right < right + reach - 0.5 || p.top > upper - reach + 0.5 || p.bottom < bottom + reach - 0.5);
    if (reach > 0 && cuts) say('the frame around a control is cut off', el);
  }

  // 6. A state is a dot or a word. No box has a colored line at its left.
  const colored = (color) => { const [r, g, b, a] = rgba(color); return a > 0.2 && Math.max(r, g, b) - Math.min(r, g, b) > 40; };
  for (const el of all) {
    const s = style(el), box = el.getBoundingClientRect();
    const border = parseFloat(s.borderLeftWidth) > 1 && parseFloat(s.borderRightWidth) < parseFloat(s.borderLeftWidth) && colored(s.borderLeftColor);
    const bar = box.width <= 4 && box.height >= 16 && s.position === 'absolute' && colored(s.backgroundColor)
      && Math.abs(box.left - el.offsetParent?.getBoundingClientRect().left) < 2;
    if (border || bar) say('a box has a colored line at its left', el);
  }

  // 7. An icon beside words stands on their line, and not on one of its own above them.
  for (const icon of all.filter((el) => el.matches('svg.app-icon'))) {
    let around = icon.parentElement;
    while (/^inline(-block)?$/.test(style(around).display)) around = around.parentElement;
    if (/flex|grid/.test(style(around).display)) continue;
    if (!shown(icon) || ![...around.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent.trim())) continue;
    // It can follow the last word as well as stand before the first.
    const words = document.createTreeWalker(around, NodeFilter.SHOW_TEXT, (n) => (/[^\s\u2060]/.test(n.data) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP));
    const range = document.createRange();
    const lines = [];
    while (words.nextNode()) { range.selectNodeContents(words.currentNode); lines.push(...range.getClientRects()); }
    const box = icon.getBoundingClientRect();
    if (lines.every((line) => box.bottom <= line.top + 1 || box.top >= line.bottom - 1)) say('an icon is on another line than its words', around);
  }

  // 8. The bar names the page, and no heading below says it again; the small word over a group of a
  //    list may. Nor is there a second bar under it; a line that tells of something is
  //    none, nor are the tabs of a page whose name takes the whole bar of a phone, nor the name of
  //    a file that stays while its lines pass.
  const plain = (el) => (el.textContent ?? '').replace(/\s+/g, ' ').trim().toLowerCase();
  const bar = document.querySelector('.topbar');
  const pageName = bar?.querySelector('.topbar__name');
  if (pageName && plain(pageName)) {
    for (const el of all.filter((e) => e.matches('h1, h2') && !e.matches('.eyebrow') && !bar.contains(e) && shown(e) && plain(e) === plain(pageName))) say('the name of the page stands twice', el);
  }
  if (bar) {
    const edge = bar.getBoundingClientRect();
    for (const el of all.filter((e) => !bar.contains(e) && !e.contains(bar) && !e.matches('[role=alert], [role=status], :has(> [role=tablist]), .diff-file > header'))) {
      const box = el.getBoundingClientRect();
      const under = Math.abs(box.top - edge.bottom) < 3 && box.width > edge.width * 0.9 && box.height >= 28 && box.height <= 60;
      if (under && parseFloat(style(el).borderBottomWidth) > 0 && el.querySelector(CONTROL)) say('a second bar lies under that of the page', el);
    }
  }

  // 9. A finger presses everything on a phone, so what it presses is 40px high, with the room
  //    around it that belongs to it: around a name, the row that does the same. A link within a
  //    text is as high as its line, and so are the lines of a diff and what is drawn to a scale.
  const inText = (el) => el.matches('a, mark') && (!!el.closest('.prose-content') || (style(el).display.startsWith('inline') && [...el.parentElement.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.data.trim())));
  const inRow = (el) => {
    const over = getComputedStyle(el, '::after');
    const covers = over.position === 'absolute' && over.top === '0px' && over.bottom === '0px';
    const row = el.closest(`li, .release__line, .pick, [data-task]${covers ? ', .row' : ''}`);
    return !!row && row.getBoundingClientRect().height >= 39.5 && (covers || style(row).cursor === 'pointer');
  };
  const LIES_OVER = '.cover, .at-bottom, .pane-edge, .chat-window, .search-list, [role=menu], [role=listbox], [role=dialog]';
  if (matchMedia('(max-width: 860px)').matches) {
    for (const el of all.filter((e) => e.matches(CONTROL) && style(e).pointerEvents !== 'none' && !e.closest('.cm-editor, .xterm, .diff-lines, .week, svg') && !inText(e) && !inRow(e))) {
      const real = el.getBoundingClientRect(), box = shown(el);
      if (real.height >= 39.5 || !box || box.bottom - box.top < real.height - 1) continue;
      const x = (box.left + box.right) / 2, y = (real.top + real.bottom) / 2;
      const pane = windowOf(el);
      const inTheWay = (at) => {
        const hit = at > pane.top && at < pane.bottom ? document.elementFromPoint(x, at) : null;
        // Beyond its pane, or under what lies over the page now, the rest comes with scrolling.
        const free = !hit || el.contains(hit) || !!hit.closest('label')?.contains(el) || (!!hit.closest(LIES_OVER) && !hit.closest(LIES_OVER).contains(el));
        return free ? null : hit;
      };
      const over = inTheWay(y - 19) ?? inTheWay(y + 19);
      if (over && !inTheWay(y)) say('a finger has less than 40px to press', el, `(${Math.round(real.height)}px, beside ${describe(over)})`);
    }
  }

  // 10. The frame of the page stays where it is, also when something in it is brought into view.
  const frame = [...parents(document.querySelector('.topbar') ?? document.body), ...all.filter((e) => !e.matches('input') && !/auto|scroll/.test(style(e).overflowX) && e.scrollLeft)];
  for (const p of frame) if (p.scrollLeft || p.scrollTop) say('the frame of the page was moved', p, `by ${p.scrollLeft}px, ${p.scrollTop}px`);

  //    Where a person of a phone writes something new, the thumb reaches it. One of several fields
  //    of a form stands where the form has it, and so does a text that is there already.
  if (innerWidth <= 860) {
    const fields = all.filter((e) => e.matches('textarea, [role="textbox"], input:is([type="text"], :not([type]))') && !e.matches('[role="combobox"]') && !e.closest('.search-field, .field-wrap, .topbar'));
    const isNew = (el) => (el.matches('textarea') ? !el.value : !!el.querySelector('.cm-placeholder'));
    if (fields.length === 1 && !fields[0].matches('input') && isNew(fields[0]) && !fields[0].closest('.row') && fields[0].getBoundingClientRect().top < innerHeight / 2) say('a field to write in is out of reach of the thumb', fields[0]);
  }

  //    The values in the corner of a field are short words, and a cut one is hard to guess.
  for (const word of all.filter((e) => e.matches('.md-field__beside .btn *'))) {
    if (word.clientWidth && word.scrollWidth > word.clientWidth + 1 && style(word).overflowX !== 'visible') say('a value in a field is cut', word, `(${word.scrollWidth - word.clientWidth}px)`);
  }

  //    What a list ends with comes out from under the bar at the foot.
  const foot = document.querySelector('.bottom-bar');
  if (foot && visible(foot)) {
    const edge = foot.getBoundingClientRect().top;
    const words = (el) => [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.data.trim());
    const fixed = (el) => [el, ...parents(el)].some((p) => style(p).position === 'fixed' || style(p).clipPath === 'inset(50%)');
    for (const el of all.filter((e) => (e.matches(CONTROL) || words(e)) && !e.closest('.at-bottom') && !fixed(e))) {
      const box = el.getBoundingClientRect();
      const up = [...parents(el)].filter(scrolls).reduce((sum, p) => sum + p.scrollHeight - p.clientHeight - p.scrollTop, 0);
      if (box.bottom - up > edge + 1 && !lost(el, box)) say('the end of a page stays under the bar at the foot', el, `(${Math.round(box.bottom - up - edge)}px)`);
    }
  }

  // 11. Few sizes. What matters less is paler, not smaller, so a page has the size of its text, that
  //     of its small print and that of its title. A document has its own, and a mark is no text.
  const DOCUMENT = '.prose-content, .cm-editor, .xterm, .diff-lines, .problem__code, .week, svg, canvas, .chart, .avatar, .mark-tile, .page-sign, .page-tile, kbd, .topbar, .app-rail, .bottom-bar, pre, code';
  const sizes = new Map();
  for (const el of all) {
    if (el.closest(DOCUMENT) || !shown(el)) continue;
    const text = [...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.data.trim()).join('');
    if (!text) continue;
    const size = Math.round(parseFloat(style(el).fontSize) * 10) / 10;
    sizes.set(size, sizes.get(size) ?? el);
  }
  if (sizes.size > 4) found.push(`a page has ${sizes.size} sizes of text: ${[...sizes].sort(([a], [b]) => a - b).map(([size, el]) => `${size}px ${describe(el)}`).join(', ')}`);

  //     Each of them is one of the scale for this width, and so is its weight (tokens.css). What an
  //     input shows is text as well. ownType names what has a type of its own, and why.
  const token = (name) => style(document.documentElement).getPropertyValue(name).trim();
  const SIZES = ['xs', 'sm', 'base', 'lg', 'xl', '2xl'].map((step) => parseFloat(token(`--fs-${step}`)));
  const WEIGHTS = ['400', token('--fw-medium'), token('--fw-strong')];
  const OWN_TYPE = ownType.map(({ where }) => where).join();
  const hasText = (el) => (el.matches('input:not([type=checkbox], [type=radio], [type=range], [type=color]), textarea') ? !!(el.value || el.placeholder)
    : [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.data.trim()));
  for (const el of all.filter((e) => hasText(e) && !e.closest(OWN_TYPE) && shown(e))) {
    const { fontSize, fontWeight } = style(el);
    if (!SIZES.some((size) => Math.abs(size - parseFloat(fontSize)) < 0.01)) say('a size of text that is not in the scale', el, `(${fontSize}, wants one of ${SIZES.join(', ')})`);
    if (!WEIGHTS.includes(fontWeight)) say('a weight that the design does not have', el, `(${fontWeight})`);
  }

  // 12. What is typed on a sheet is in a field with a frame, so that it is seen where to type, and
  //     nothing in or below it has a second one. On a phone nothing at all is below it: a thumb
  //     reaches it there, and the keyboard is under it.
  const sheet = document.querySelector('.sheet-write')?.closest('[role=dialog]');
  if (sheet && top.contains(sheet)) {
    const FIELD = '.sheet-write .prompt-box';
    const framed = (el) => ['Top', 'Right', 'Bottom', 'Left'].every((side) => parseFloat(style(el)[`border${side}Width`]) > 0 && rgba(style(el)[`border${side}Color`])[3] > 0.05);
    if (!all.some((e) => e.matches(FIELD) && framed(e))) say('it is not seen where to type on a sheet', sheet);
    for (const el of all.filter((e) => !e.matches(FIELD) && e.matches('input:not([type=checkbox], [type=radio]), textarea, [role=textbox], [role=combobox], .field, .prompt-box, .select-button') && framed(e))) say('a value on a sheet has a frame', el);
    const lowest = Math.max(...all.filter((e) => e.matches(FIELD)).map((e) => e.getBoundingClientRect().bottom));
    if (matchMedia('(max-width: 720px)').matches) {
      for (const el of all.filter((e) => e.matches(CONTROL) && sheet.contains(e) && !e.closest(FIELD) && shown(e)?.top >= lowest)) say('it is below the field of a sheet', el);
    }
  }

  const ids = new Map();
  for (const el of document.querySelectorAll('[id]')) if (outside(el)) ids.set(el.id, (ids.get(el.id) ?? 0) + 1);
  for (const [id, n] of ids) if (n > 1) found.push(`the id “${id}” is on ${n} elements`);
  return [...new Set(found)];
}
