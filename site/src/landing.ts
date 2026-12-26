import type { Assets, Film } from './assets.ts';
import { escapeHtml, rootOf } from './html.ts';
import { accounts, icons } from './icons.ts';
import { page } from './layout.ts';
import { shot } from './markdown.ts';
import { lowerFirst } from './words.ts';
import { doerOf, type SwitchId } from './steps.ts';
import { FILES, INSTALL, REPOSITORY, type Text } from './text.ts';

export function landing(text: Text, assets: Assets): string {
  const root = rootOf(text.path);
  const body = [hero(text, root), way(text), film(text, root, assets), autonomy(text), screens(text, root, assets), planned(text), facts(text), install(text, root)].join('\n');
  return page({ path: text.path, title: text.title, description: text.description, text, body, assets });
}

function command(line: string, text: Text): string {
  return `<div class="command"><code>${escapeHtml(line).replace('/changkun/', '<wbr>/changkun/').replace('install.sh', '<wbr>install.sh').replace('| sh', '<span>| sh</span>')}</code><button type="button" data-copy="${escapeHtml(line)}" data-done="${text.copy.done}" data-failed="${text.copy.failed}">${text.copy.label}</button></div>`;
}

function hero(text: Text, root: string): string {
  return `<section class="hero wide">
<h1>${text.hero.title.map((sentence) => `<span>${sentence}</span>`).join(' ')}</h1>
<div class="hero-row">
<p class="lead">${text.hero.text}</p>
<div class="hero-start">
${command(INSTALL, text)}
<p><a class="button" href="${root}docs/">${text.hero.guide}${text.english}</a> <a class="button" href="#install">${text.install.title}</a></p>
</div>
</div>
<p class="runs"><span>${text.hero.runs}</span> ${accounts.map((a) => `<span class="agent">${a.mark}${a.name}</span>`).join(' ')}</p>
</section>`;
}

function way({ way: w }: Text): string {
  return `<section class="way wide" aria-labelledby="way-title">
<div class="heading"><h2 id="way-title">${w.title}</h2><p>${w.text}</p></div>
<ol>${w.steps.map((step) => `<li><b>${step.name}</b><span>${step.text}</span></li>`).join('')}</ol>
</section>`;
}

const VERSIONS = ['desktop', 'desktop-dark', 'phone', 'phone-dark'];

function film(text: Text, root: string, assets: Assets): string {
  const { film: f } = text;
  const data = VERSIONS.filter((name) => assets.films[name]).map((name) => sources(name, assets, root)).join(' ');
  const { desktop, phone } = assets.films;
  if (!desktop || !phone) return '';
  const shape = ({ width, height }: Film) => `${width} / ${height}`;
  return `<section class="film wide" aria-labelledby="film-title">
<h2 id="film-title">${f.title}</h2>
<div class="film-box" data-film data-parts='${JSON.stringify(Object.fromEntries(VERSIONS.map((v) => [v, { parts: assets.films[v].parts, seconds: assets.films[v].seconds }])))}' ${data}>
<div class="film-frame" style="--desktop: ${shape(desktop)}; --phone: ${shape(phone)}">
<img class="film-still wide-only" src="${assets.url('film/desktop.webp', root)}" alt="${f.label}" width="${desktop.width}" height="${desktop.height}">
<img class="film-still narrow-only" src="${assets.url('film/phone.webp', root)}" alt="" width="${phone.width}" height="${phone.height}" loading="lazy">
<video muted playsinline preload="none" tabindex="-1" aria-label="${f.label}" hidden></video>
<button class="film-play" type="button" data-play="${f.play}" data-pause="${f.pause}" aria-label="${f.play}" hidden>${icons.play}${icons.pause}</button>
</div>
<ol class="film-parts">${f.parts.map((part, i) => `<li><button type="button" data-part="${i}"><span class="film-progress"></span><b>${i + 1}. ${part.title}</b><span>${part.text}</span></button></li>`).join('')}</ol>
</div>
<p class="note">${f.note}</p>
</section>`;
}

/** The files of one version of the film, as attributes that the script reads. */
function sources(name: string, assets: Assets, root: string): string {
  return ['webm', 'mp4', 'webp'].filter((ending) => assets.has(`film/${name}.${ending}`))
    .map((ending) => `data-src-${name}-${ending}="${assets.url(`film/${name}.${ending}`, root)}"`).join(' ');
}

/** The switches that are on when the page opens. */
const ON: SwitchId[] = ['implement', 'test'];

function autonomy(text: Text): string {
  const { autonomy: a } = text;
  const left = a.steps.filter((s) => doerOf(s.id, ON) === 'you').map((s) => s.name);
  const doers = Object.entries(a.by).map(([who, name]) => `<span class="by-${who}">${name}</span>`).join('');
  return `<section class="autonomy wide" aria-labelledby="autonomy-title" data-autonomy data-last="${escapeHtml(a.leftAtLast)}" data-between="${a.between}">
<div class="heading"><h2 id="autonomy-title">${a.title}</h2><p>${a.text}</p></div>
<ul class="switches">${a.switches.map((s) => `<li><label><input type="checkbox" role="switch" name="${s.id}"${ON.includes(s.id) ? ' checked' : ''}><span class="switch" aria-hidden="true"></span><span><b>${s.name}</b><small>${s.text}</small></span></label></li>`).join('')}</ul>
<div class="wall">
<ol class="bricks">${a.steps.map((s) => `<li data-step="${s.id}" data-by="${doerOf(s.id, ON)}"><b>${s.name}</b><span class="by">${doers}</span></li>`).join('')}</ol>
<p class="left" aria-live="polite"><b>${a.left}</b> <span>${left.map((name) => lowerFirst(name)).join(a.between)}</span></p>
</div>
</section>`;
}

function screens(text: Text, root: string, assets: Assets): string {
  const { screens: s } = text;
  const picture = (name: string) => assets.url(name, root);
  return `<section class="screens wide" aria-labelledby="screens-title">
<h2 id="screens-title">${s.title}</h2>
<ul data-screens>${s.list.map((screen, i) => `<li${i === 0 ? ' class="open"' : ''}>
<h3><button type="button" aria-pressed="${i === 0}">${screen.name} <small>${screen.short}</small></button></h3>
<div class="screen">${shot(screen.picture, screen.alt, picture, s.enlarge)}<p>${screen.text} <a href="${root}${screen.page}" aria-label="${s.read}: ${screen.name}">${s.read}</a>${text.english}</p></div>
</li>`).join('\n')}</ul>
<p class="note">${s.more}</p>
</section>`;
}

function planned(text: Text): string {
  const { planned: p } = text;
  return `<section class="facts wide" aria-labelledby="planned-title">
<div class="heading"><h2 id="planned-title">${p.title}</h2><p>${p.text}</p></div>
<dl>${p.rows.map((row) => `<div><dt><a href="${REPOSITORY}/blob/main/specs/${row.spec}.md">${row.name}</a>${text.english}</dt><dd>${row.text}</dd></div>`).join('')}</dl>
</section>`;
}

function facts({ facts: f }: Text): string {
  return `<section class="facts wide" aria-labelledby="facts-title">
<h2 id="facts-title">${f.title}</h2>
<dl>${f.rows.map((row) => `<div><dt>${row.name}</dt><dd>${row.text}</dd></div>`).join('')}</dl>
</section>`;
}

function install(text: Text, root: string): string {
  const { install: i } = text;
  return `<section class="install wide" id="install" aria-labelledby="install-title">
<h2 id="install-title">${i.title}</h2>
<div class="install-main"><h3>${i.command.title}</h3>${command(INSTALL, text)}<p class="note">${i.command.text}</p></div>
<div class="install-files"><h3>${i.files.title}</h3><p>${FILES.map((f) => `<a class="button" href="${f.url}">${f.name}</a>`).join(' ')}</p><p class="note">${i.files.text} <a href="${REPOSITORY}/releases/latest">${i.files.all}</a></p></div>
<div class="install-needs"><h3>${i.needs.title}</h3><ul>${i.needs.list.map((n) => `<li>${n}</li>`).join('')}</ul></div>
<div class="install-first"><h3>${i.first.title}</h3><dl>${i.first.steps.map((s) => `<div><dt><code>${s.command}</code></dt><dd>${s.text}</dd></div>`).join('')}</dl><p><a href="${root}docs/getting-started/">${i.first.next}${text.english ? '' : icons.arrow}</a>${text.english}</p></div>
</section>`;
}
