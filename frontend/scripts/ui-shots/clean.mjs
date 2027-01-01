// Takes out of a recording what is about the computer that made it. What stays is the
// invented project, in a home folder that says nobody's name.
import { networkInterfaces, userInfo } from 'node:os';

export const FOLDER = '/home/me/agentlog';

/**
 * The name of a computer where it says whose it is, and else nothing. On the hotspot of a phone a
 * computer has the name of the phone, and "iPhone" is a word of the example as well.
 */
const whose = (computer) => (/^(iphone|ipad|i?mac|macbook([- ]?(air|pro))?)(-\d+)?(\.|$)/i.test(computer) ? '' : computer);

/** What a published recording must never hold. The names are read where it is made, so that no file has them. */
export function traces(computer) {
  const { username, homedir } = userInfo();
  const names = [username, whose(computer), whose(computer).split('.')[0]].filter((name) => name.length > 2 && !['root', 'runner', 'localhost'].includes(name));
  const word = (name) => new RegExp(`(?<![\\w-])${name.replace(/[^\w]/g, '\\$&')}(?![\\w-])`, 'i');
  const addresses = Object.values(networkInterfaces()).flat().filter((at) => !at.internal).map((at) => at.address);
  return [
    ...names.map(word), ...addresses, homedir, '/Users/', '/private/', '/var/folders', '/tmp/', 'C:\\\\Users',
    /(?<![\w-])sk-[\w-]{8}/, /gh[pousr]_[A-Za-z0-9]{20}/, /AKIA[0-9A-Z]{16}/, /-----BEGIN [A-Z ]*PRIVATE KEY/, /serverApiKey|Bearer [\w-]{16}/,
  ];
}

/** The invented person has the name of a real one, who may be the user of the computer as well. */
const PERSON = /Changkun( Ou)?\b|"changkun"|(?<=github\.com\/)changkun(?=\/wallfacer)|\bchangkun(?=, who belongs)/g;

/** Where a text has something that must not be in it, with the words around. `computer` is the name of the one that made it. */
export function leaksIn(all, computer) {
  const text = all.replace(PERSON, '');
  return traces(computer).flatMap((trace) => {
    const at = typeof trace === 'string' ? text.indexOf(trace) : text.search(trace);
    return at < 0 ? [] : [`${trace}: …${text.slice(Math.max(0, at - 60), at + 80)}…`];
  });
}

/** Gives a function that puts the invented folder in place of the one that the demo ran in. */
export function cleaner({ folder, workspace, kept, port, computer }) {
  const root = folder.slice(0, folder.lastIndexOf('/'));
  const names = [
    [new RegExp(`(?:/private)?${folder.replace(/^\/private/, '').replace(/[^\w]/g, '\\$&')}`, 'g'), FOLDER],
    [new RegExp(`(?:/private)?${root.replace(/^\/private/, '').replace(/[^\w]/g, '\\$&')}/home`, 'g'), '/home/me'],
    [new RegExp(`(?:/private)?${root.replace(/^\/private/, '').replace(/[^\w]/g, '\\$&')}/data`, 'g'), '/home/me/.latere'],
    [/(?:\/[^\s/]+)+\/wallfacer (?=restore )/g, 'wallfacer '],
    ...(whose(computer) ? [[new RegExp(computer.replace(/[^\w]/g, '\\$&'), 'gi'), 'studio.local']] : []),
    [new RegExp(`${workspace}|${kept}`, 'g'), 'latere'],
    [new RegExp(`localhost:${port}`, 'g'), 'localhost:8080'],
    [/localhost:[1-9]\d{4}\b/g, 'localhost:5173'], // the app of a preview gets any port that is free
    [/\/page\/[A-Z2-7]{26}\//g, '/page/agentlog/'], // the key of a server that has ended
    // The data that the pictures invent for GitHub has a folder of its own.
    [/^\/agentlog(?=$|[-/:&])/g, FOLDER],
  ];
  // What has got an ID by chance is counted, so that the next recording has the same ones.
  const byChance = new Map();
  const numbered = (id) => {
    if (/^(.)\1{7}-|^c(\d)\2{6}-|^0{8}-|^e\d{7}-/.test(id)) return id;
    if (!byChance.has(id)) byChance.set(id, `00000000-0000-4000-8000-${String(byChance.size + 1).padStart(12, '0')}`);
    return byChance.get(id);
  };
  names.push([/\b[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\b/g, numbered]);
  const text = (it) => names.reduce((said, [found, name]) => said.replace(found, name), it);
  const clean = (value) => {
    if (typeof value === 'string') return text(value);
    if (Array.isArray(value)) return value.map(clean);
    if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([name, one]) => [text(name), clean(one)]));
    return value;
  };
  return clean;
}
