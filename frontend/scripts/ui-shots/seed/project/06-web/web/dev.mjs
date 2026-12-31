// Serves the page with a week to try, for whoever changes it: make dev
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';

const hours = (h) => h * 3_600_000_000_000;
const API = {
  '/api/week': [
    { Project: 'website', Total: hours(11.5) }, { Project: 'agentlog', Total: hours(8.25) },
    { Project: 'docs', Total: hours(3) }, { Project: 'mobile app', Total: hours(1.75) },
  ],
};
const TYPES = { html: 'text/html', css: 'text/css', js: 'text/javascript' };

const server = createServer(async ({ url }, res) => {
  console.log(`GET ${url}`);
  if (API[url]) return res.setHeader('Content-Type', 'application/json').end(JSON.stringify(API[url]));
  const name = url === '/' ? 'index.html' : url.slice(1);
  try {
    const file = await readFile(new URL(name, import.meta.url));
    return res.setHeader('Content-Type', TYPES[name.split('.').at(-1)] ?? 'text/plain').end(file);
  } catch {
    return res.writeHead(404).end('There is no such page.');
  }
});
server.listen(process.env.PORT ?? 7171, 'localhost', () => console.log(`http://localhost:${server.address().port}`));
