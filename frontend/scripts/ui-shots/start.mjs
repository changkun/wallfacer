// Writes to the task about signing out, so that an agent works on it while the
// demo is looked at, and once more while it does. The server would give up a task that was running before it
// started, so this cannot be written with the data.
import { TASK } from './ids.mjs';

const base = process.env.BASE;
const key = /serverApiKey:\s*"([^"]*)"/.exec(await (await fetch(base)).text())?.[1];
const headers = { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' };
const { workspaces: [{ org, id }] } = await (await fetch(`${base}/api/workspaces`, { headers })).json();
const url = `${base}/api/o/${org}/w/${id}/tasks/${TASK.signOut}`;
async function say(message) {
  const answer = await fetch(`${url}/feedback`, { method: 'POST', headers, body: JSON.stringify({ message }) });
  if (!answer.ok) throw new Error(`the message was refused: ${answer.status} ${await answer.text()}`);
}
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
