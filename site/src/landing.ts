import type { Assets } from './assets.ts';
import { escapeHtml, rootOf } from './html.ts';
import { accounts, icons } from './icons.ts';
import { page } from './layout.ts';
import { doerOf, type Doer, type SwitchId } from './steps.ts';
import { FILES, INSTALL, REPOSITORY, type Text } from './text.ts';

export function landing(text: Text, assets: Assets): string {
  const root = rootOf(text.path);
  const body = [hero(text, root), demo(text, root, assets), way(text), autonomy(text), screens(text, root), facts(text), install(text, root)].join('\n');
  return page({ path: text.path, other: text.other.path, title: text.title, description: text.description, text, body, assets });
}

function command(line: string, text: Text): string {
  return `<div class="command"><code>${escapeHtml(line).replace('/changkun/', '<wbr>/changkun/').replace('install.sh', '<wbr>install.sh').replace('| sh', '<span>| sh</span>')}</code><button type="button" data-copy="${escapeHtml(line)}" data-done="${text.copy.done}" data-failed="${text.copy.failed}">${text.copy.label}</button></div>`;
}

function hero(text: Text, root: string): string {
  return `<section class="hero wide">
<h1>${text.hero.title.map((sentence) => `<span>${sentence}</span>`).join(' ')}</h1>
<div>
<p class="lead">${text.hero.text}</p>
<p class="hero-start"><a class="button button--main" href="#install">${text.install.title}</a> <a class="button" href="${root}${text.path}docs/">${text.hero.guide}</a></p>
<p class="runs"><span>${text.hero.runs}</span> ${accounts.map((a) => `<span class="agent">${a.mark}${a.name}</span>`).join(' ')}</p>
</div>
</section>`;
}

function way({ way: w }: Text): string {
  return `<section class="way wide" aria-labelledby="way-title">
<div class="heading"><h2 id="way-title">${w.title}</h2><p>${w.text}</p></div>
<ol class="facts">${w.steps.map((step) => `<li><b>${step.name}</b><span>${step.text}</span></li>`).join('')}</ol>
</section>`;
}

/** The window with the console. Until somebody starts it, it is a picture. */
function demo(text: Text, root: string, assets: Assets): string {
  const { demo: d } = text;
  const inLanguage = text.path ? `-${text.path.slice(0, -1)}` : '';
  const pictures = [['wide', 1120, 700], ['narrow', 390, 520]].flatMap(([form, width, height]) => ['light', 'dark'].map((theme) =>
    `<img class="${form}-only on-${theme}" src="${assets.url(`demo-${form}-${theme}${inLanguage}.webp`, root)}" alt="" width="${width}" height="${height}" loading="lazy">`));
  const story = ({ id, name, text: says, onPhone }: (typeof d.stories)[number]) =>
    `<li><button type="button" aria-pressed="false" data-story="${id}" data-says="${says}"${onPhone ? ` data-on-phone="${onPhone}"` : ''}><b>${name}</b><span>${says}</span></button></li>`;
  return `<section class="demo wide" aria-label="${d.label}" data-demo="${root}demo/">
<ul class="stories">${d.stories.map(story).join('')}</ul>
<div class="demo-window">
<div class="demo-bar"><button class="button" type="button" data-back>${icons.back}${d.back}</button><p data-now></p><button class="button" type="button" data-again>${d.again}</button></div>
<div class="demo-page">${pictures.join('')}<button type="button" data-start><span class="button button--main" data-loading="${d.loading}" data-failed="${d.failed}">${d.start}</span></button></div>
</div>
<div class="demo-foot"><p class="note">${d.note}</p><p class="demo-buttons" hidden><button class="button" type="button" data-again>${d.again}</button><button class="button" type="button" data-large>${d.large}</button></p></div>
</section>`;
}

/** The switches that are on when the page opens. */
const ON: SwitchId[] = ['implement'];

function autonomy(text: Text): string {
  const { autonomy: a } = text;
  const steps = a.steps.map((step, at) => ({ doer: doerOf(step.id, ON), item: `<li data-step="${step.id}" data-at="${at}">${step.name}</li>` }));
  const group = (doer: Doer, name: string) => {
    const items = steps.filter((step) => step.doer === doer).map((step) => step.item).join('');
    return `<div data-doer="${doer}"${items ? '' : ' hidden'}><h3>${name}</h3><ul>${items}</ul></div>`;
  };
  return `<section class="autonomy wide" aria-labelledby="autonomy-title" data-autonomy>
<div class="heading"><h2 id="autonomy-title">${a.title}</h2><p>${a.text}</p></div>
<div class="autonomy-row">
<ul class="switches">${a.switches.map((s) => `<li><label><input type="checkbox" role="switch" name="${s.id}"${ON.includes(s.id) ? ' checked' : ''}><span class="switch" aria-hidden="true"></span><span class="switch-text"><b>${s.name}</b>${s.text ? `<small>${s.text}</small>` : ''}</span></label></li>`).join('')}</ul>
<div class="doers" aria-live="polite">${(['you', 'wallfacer', 'nobody'] as const).map((doer) => group(doer, a.by[doer])).join('')}</div>
</div>
</section>`;
}

function screens(text: Text, root: string): string {
  const { screens: s } = text;
  const name = (screen: (typeof s.list)[number]) => (screen.at
    ? `<button type="button" title="${s.open}" data-at="${escapeHtml(screen.at)}" data-says="${escapeHtml(screen.text.replace(/<[^>]+>/g, ''))}">${screen.name}${icons.open}</button>`
    : screen.name);
  return `<section class="wide" aria-labelledby="screens-title">
<div class="heading"><h2 id="screens-title">${s.title}</h2><p>${s.text}</p></div>
<ul class="facts screens">${s.list.map((screen) => `<li><div><h3>${name(screen)}</h3><a href="${root}${text.path}${screen.page}" aria-label="${s.read}: ${screen.name}">${s.read}</a></div><span>${screen.text}</span></li>`).join('')}</ul>
</section>`;
}

function facts({ facts: f }: Text): string {
  return `<section class="wide" aria-labelledby="facts-title">
<h2 id="facts-title">${f.title}</h2>
<dl class="facts">${f.rows.map((row) => `<div><dt>${row.name}</dt><dd>${row.text}</dd></div>`).join('')}</dl>
</section>`;
}

function install(text: Text, root: string): string {
  const { install: i } = text;
  return `<section class="install wide" id="install" aria-labelledby="install-title">
<h2 id="install-title">${i.title}</h2>
<div class="install-main"><h3>${i.command.title}</h3>${command(INSTALL, text)}<p class="note">${i.command.text}</p></div>
<div class="install-files"><h3>${i.files.title}</h3><p>${FILES.map((f) => `<a class="button" href="${f.url}">${f.name}</a>`).join(' ')}</p><p class="note">${i.files.text} <a href="${REPOSITORY}/releases/latest">${i.files.all}</a></p></div>
<div class="install-needs"><h3>${i.needs.title}</h3><ul>${i.needs.list.map((n) => `<li>${n}</li>`).join('')}</ul></div>
<div class="install-first"><h3>${i.first.title}</h3><dl>${i.first.steps.map((s) => `<div><dt><code>${s.command}</code></dt><dd>${s.text}</dd></div>`).join('')}</dl><p><a href="${root}${text.path}docs/getting-started/">${i.first.next}${icons.arrow}</a></p></div>
</section>`;
}
