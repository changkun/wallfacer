// What an agent of the demo does with a text of the visitor. No model reads it, and the agent says
// so, but the work goes the same way as any other.
import type { Work } from '../agent';
import { added, withFiles } from '../diff';

const quoted = (text: string) => text.trim().split('\n').map((line) => `> ${line}`).join('\n');
const titleOf = (text: string) => text.trim().split('\n')[0].replace(/[`#*]/g, '').slice(0, 70);

export const onTask = (prompt: string): Work => ({
  steps: [
    { read: 'README.md' }, { read: 'internal/cli/cli.go' }, { search: 'func ', in: 'internal/cli' },
    { say: 'I know the parts that this is about. I write down what is asked first.' },
    { write: 'docs/ideas.md', text: prompt },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/cli\t0.091s\nok  \tagentlog/internal/report\t0.031s' },
  ],
  answer: 'The demo has no model behind it, so I have only put your text into `docs/ideas.md`.\n\nIn Wallfacer an agent reads the task, changes the code in a working copy of its own, runs the tests and hands the result over as it is here: you read the changes, answer with a message or a comment, and merge.',
  commit: 'docs: an idea',
  diff: () => added('docs/ideas.md', `# Ideas\n\n${prompt}\n`),
  evidence: [{ says: 'The tests pass with the change.', by: 'output', run: 'make test', after: 'ok  \tagentlog/internal/cli\t0.091s' }],
});

/** The agent goes on after a message about work for which nothing is written down. */
export const onMessage = (said: string): Work => ({
  steps: [
    { think: 'The message is about the work that is there. I look at it again.' }, { run: 'git diff main', about: 'Read the changes', gives: '' },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/cli\t0.091s' },
  ],
  answer: `The demo has no model behind it, so your message is only written down in \`docs/ideas.md\`. In Wallfacer the agent goes on from here with everything that it knows about the task.`,
  diff: (before) => withFiles(before, added('docs/ideas.md', `# Ideas\n\n${said || 'See the comments.'}\n`)),
  evidence: [{ says: 'The tests pass with the change.', by: 'output', run: 'make test', after: 'ok  \tagentlog/internal/cli\t0.091s' }],
  seconds: 10,
});

export const inChat = (message: string): Work => ({
  steps: [{ read: 'README.md' }, { search: 'func ', in: 'internal' }],
  answer: `The demo has no model behind it, so I cannot answer this. In Wallfacer an agent reads the code and answers here:\n\n${quoted(message)}\n\nI can make a task of it. Start it to see how an agent works.\n\n\`\`\`task ${titleOf(message)}\n${message.replaceAll('```', "'''")}\n\`\`\``,
  seconds: 5,
});
