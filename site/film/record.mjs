// Records one film. demo.sh runs it beside the console, and record.sh runs demo.sh.
//
//   node record.mjs --name desktop --out <folder>
//
// desktop and phone are the long film of lead.mjs, every other name is a short one of clips.mjs. A
// name that ends in -dark is the same film in dark colors. It leaves <name>.mkv, without loss,
// <name>.png for the poster, and <name>.json with the size, the length and the times of the parts.
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { clip } from './clips.mjs';
import { lead } from './lead.mjs';
import { option, record } from './stage.mjs';

const [name, out] = [option('name'), option('out')];
const which = name.replace(/-dark$/, '');
// The scenes need Playwright, which is in the folder in which demo.sh starts this.
const { SCENES } = await import(pathToFileURL(join(process.cwd(), 'scenes.mjs')));
const film = ['desktop', 'phone'].includes(which) ? lead(which === 'phone') : clip(which, SCENES);
const at = await film.prepare?.() ?? film.at;
const recorded = await record({ ...film, at, name, out, dark: name !== which }, film.story);
writeFileSync(join(out, `${name}.json`), `${JSON.stringify(recorded, null, 2)}\n`);
console.log(`${name}: ${recorded.seconds} s`);
