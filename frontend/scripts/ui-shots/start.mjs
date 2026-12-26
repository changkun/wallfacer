// What of the demo has to run and so cannot be written with the data: the app of the
// task about the page, and an agent at the task about signing out, with another message
// while it works. The server would give up a task that was running before it started.
import { TASK } from './ids.mjs';

const base = process.env.BASE;
const key = /"serverApiKey":"([^"]*)"/.exec(await (await fetch(base)).text())?.[1];
const headers = { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' };
const { workspaces: [{ org, id, folders }] } = await (await fetch(`${base}/api/workspaces`, { headers })).json();
const here = `${base}/api/o/${org}/w/${id}`;
const url = `${here}/tasks/${TASK.signOut}`;
async function ask(method, address, body) {
  const answer = await fetch(address, { method, headers, body: JSON.stringify(body) });
  if (!answer.ok) throw new Error(`${method} ${address} was refused: ${answer.status} ${await answer.text()}`);
}
await ask('PUT', `${base}/api/workspaces/${id}`, { programs: [{ name: 'web', folder: folders[0], start: 'make dev' }] });
await ask('POST', `${here}/previews/${TASK.running}`, {});
const say = (message) => ask('POST', `${url}/feedback`, { message });
await say('Yes. Tell the server, and remove the token here even if that fails.');
// The output comes for as long as the agent works, so it is read up to its last
// step. Before the agent has begun, the answer is the output of the turn before.
const until = AbortSignal.timeout(20_000);
for (;;) {
  let printed = '';
  const { body } = await fetch(`${url}/logs`, { headers, signal: until });
  for await (const part of body.pipeThrough(new TextDecoderStream())) {
    printed += part;
    if (printed.includes('50 times')) {
      // It is read when the turn ends, so there is one that waits.
      await say('Write in `docs/usage.md` how to sign out, too.');
      process.exit(0);
    }
  }
  await new Promise((done) => { setTimeout(done, 200); });
}
