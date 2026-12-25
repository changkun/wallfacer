// Writes the length of one recording and the times of its parts into film.json.
//
//   node list.mjs <folder of the film> <name>.json
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';

const [folder, recorded] = process.argv.slice(2);
const name = basename(recorded, '.json');
const file = join(folder, 'film.json');
const film = existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : {};
const probe = execFileSync('ffprobe', ['-v', 'error', '-select_streams', 'v', '-show_entries', 'stream=width,height:format=duration', '-of', 'json', join(folder, `${name}.mp4`)], { encoding: 'utf8' });
const { streams: [{ width, height }], format: { duration } } = JSON.parse(probe);
film[name] = { width, height, seconds: Math.round(duration * 100) / 100, parts: JSON.parse(readFileSync(recorded, 'utf8')).parts };
writeFileSync(file, `${JSON.stringify(film, null, 2)}\n`);
