// What the server asks an agent: the last argument of Codex, the one after -p of Claude Code, or,
// where that is an option already, what it writes to the agent's input.
import { readFileSync } from 'node:fs';

const args = process.argv.slice(2);
const given = args[0] === 'exec' ? args.at(-1) : args[args.indexOf('-p') + 1];
export const PROMPT = !given || given.startsWith('-') ? readFileSync(0, 'utf8') : given;
