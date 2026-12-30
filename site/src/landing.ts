import type { Assets } from './assets.ts';
import { escapeHtml, rootOf } from './html.ts';
import { accounts, icons } from './icons.ts';
import { page } from './layout.ts';
import { doerOf, type Doer, type SwitchId } from './steps.ts';
import { FILES, INSTALL, REPOSITORY, type Text } from './text.ts';

export function landing(text: Text, assets: Assets): string {
  const root = rootOf(text.path);
  const body = [hero(text, root), film(text, root, assets), way(text), autonomy(text), screens(text, root, assets), facts(text), install(text, root)].join('\n');
  return page({ path: text.path, title: text.title, description: text.description, text, body, assets });
}

function command(line: string, text: Text): string {
  return `<div class="command"><code>${escapeHtml(line).replace('/changkun/', '<wbr>/changkun/').replace('install.sh', '<wbr>install.sh').replace('| sh', '<span>| sh</span>')}</code><button type="button" data-copy="${escapeHtml(line)}" data-done="${text.copy.done}" data-failed="${text.copy.failed}">${text.copy.label}</button></div>`;
}

function hero(text: Text, root: string): string {
  return `<section class="hero wide">
<h1>${text.hero.title.map((sentence) => `<span>${sentence}</span>`).join(' ')}</h1>
<p class="lead">${text.hero.text}</p>
<p class="hero-start"><a class="button button--main" href="#install">${text.install.title}</a> <a class="button" href="${root}docs/">${text.hero.guide}${text.english}</a></p>
<p class="runs"><span>${text.hero.runs}</span> ${accounts.map((a) => `<span class="agent">${a.mark}${a.name}</span>`).join(' ')}</p>
</section>`;
}

function way({ way: w }: Text): string {
  return `<section class="way wide" aria-labelledby="way-title">
<div class="heading"><h2 id="way-title">${w.title}</h2><p>${w.text}</p></div>
<ol class="facts">${w.steps.map((step) => `<li><b>${step.name}</b><span>${step.text}</span></li>`).join('')}</ol>
</section>`;
}

function film(text: Text, root: string, assets: Assets): string {
  const { film: f } = text;
  return `<section class="film wide" aria-labelledby="film-title" data-parts>
<h2 id="film-title">${f.title}</h2>
${player(text, root, assets, f.label, { desktop: 'desktop', 'desktop-dark': 'desktop-dark', phone: 'phone', 'phone-dark': 'phone-dark' }, `${still(assets, root, 'desktop', 'wide-only')}${still(assets, root, 'phone', 'narrow-only')}`, `--desktop: ${shape(assets, 'desktop')}; --phone: ${shape(assets, 'phone')}`)}
<ol class="film-parts">${f.parts.map((part, i) => `<li><button type="button" data-part="${i}"><span class="film-progress"></span><b>${i + 1}. ${part.title}</b><span>${part.text}</span></button></li>`).join('')}</ol>
<p class="note">${f.note}</p>
</section>`;
}

/** A film in its frame. The script takes the recordings from data-film; until then there is a still. */
function player({ player: words }: Text, root: string, assets: Assets, label: string, versions: Record<string, string>, stills: string, style: string): string {
  const recordings = Object.fromEntries(Object.entries(versions).map(([version, name]) => {
    const { seconds, parts } = assets.film(name);
    return [version, { film: assets.url(`film/${name}.mp4`, root), poster: assets.url(`film/${name}.webp`, root), seconds, parts }];
  }));
  return `<div class="film-frame" data-film='${JSON.stringify(recordings)}' style="${style}">
${stills}
<video muted loop playsinline preload="none" tabindex="-1" aria-label="${escapeHtml(label)}"></video>
<span class="film-buttons"><button class="film-play" type="button" data-play="${words.play}" data-pause="${words.pause}" aria-label="${words.play}">${icons.play}${icons.pause}</button><button class="film-full" type="button" aria-label="${words.full}">${icons.enlarge}</button></span>
</div>`;
}
const shape = (assets: Assets, name: string) => `${assets.film(name).width} / ${assets.film(name).height}`;
const still = (assets: Assets, root: string, name: string, className: string) => `<img class="film-still ${className}" src="${assets.url(`film/${name}.webp`, root)}" alt="" width="${assets.film(name).width}" height="${assets.film(name).height}" loading="lazy">`;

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

function screens(text: Text, root: string, assets: Assets): string {
  const { screens: s } = text;
  const one = ({ film: name, label }: (typeof s.list)[number]) => {
    const { width, height } = assets.film(name);
    const stills = `${still(assets, root, name, 'on-light')}${still(assets, root, `${name}-dark`, 'on-dark')}`;
    return `<div class="${height > width ? 'screen-tall' : ''}">${player(text, root, assets, label, { film: name, 'film-dark': `${name}-dark` }, stills, `--desktop: ${shape(assets, name)}; --phone: ${shape(assets, name)}`)}</div>`;
  };
  return `<section class="screens wide" aria-labelledby="screens-title">
<h2 id="screens-title">${s.title}</h2>
<ul data-screens>${s.list.map((screen, i) => `<li${i === 0 ? ' class="open"' : ''}>
<h3><button type="button" aria-expanded="${i === 0}">${screen.name}${icons.open}</button></h3>
<div class="screen">${one(screen)}<p>${screen.text} <a href="${root}${screen.page}" aria-label="${s.read}: ${screen.name}">${s.read}</a>${text.english}</p></div>
</li>`).join('\n')}</ul>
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
<div class="install-first"><h3>${i.first.title}</h3><dl>${i.first.steps.map((s) => `<div><dt><code>${s.command}</code></dt><dd>${s.text}</dd></div>`).join('')}</dl><p><a href="${root}docs/getting-started/">${i.first.next}${text.english ? '' : icons.arrow}</a>${text.english}</p></div>
</section>`;
}
