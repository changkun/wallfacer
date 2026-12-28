// Texts that people write for tasks again and again, offered after "/" at the beginning of
// a field. What is chosen is put into the field as text: a task says what is to be done to
// whoever reads it, not the name of a command.
import { firstWord, type Suggestion, type Source } from '../ui/markdown/useSuggestions';

/** What the person fills in is in braces. Each is one paragraph, which stays one task where each paragraph becomes one. */
const TASK: [name: string, hint: string, text: string][] = [
  ['fix', 'Fix a bug, with a test', 'Fix this bug: {what goes wrong, and what should happen}. Find the cause first and write a test that fails because of it. Then fix it and see the test pass.'],
  ['test', 'Add tests', 'Add tests for {the part that has none}. Test through what callers use, and break the code once to see each test fail. Do not change what the code does.'],
  ['simplify', 'Make code simpler', 'Simplify {the part}. Nothing changes for its callers, and all tests pass as they are. The aim is less code and fewer special cases.'],
  ['update', 'Update a dependency', 'Update {the dependency} to its latest version. Read what has changed since ours, adapt the code where it has to be, and say what behaves differently now.'],
  ['docs', 'Write documentation', 'Document {what, and for whom}. Check every statement against the code, and improve the page that is there before you add one.'],
  ['speed', 'Make something faster', 'Make {what is slow} faster. Measure first and say what takes the time. Change only that, measure again, and give both numbers.'],
  ['condense', 'Condense the archived specs', 'Condense the archived specs that have not changed for {30 days}. Write what is worth keeping of them into specs/ideas.md, by subject: ideas that were not built and why, and decisions whose reason still holds. Leave out what the code, the documentation or another spec says already. Then delete their files from specs/.archive, and take them out of depends_on and out of the links in other specs.'],
];
const ANSWER: typeof TASK = [
  ['test', 'Run all tests and repair them', 'Run all tests, and repair what fails because of this change.'],
  ['explain', 'Say what was changed and why', 'Explain what you changed and why, and what you considered and left out. Do not change anything.'],
  ['smaller', 'Do the same with less', 'Make this change smaller: take out what the task does not need.'],
  ['undo', 'Take back what was not asked for', 'Take back everything that the task did not ask for, and say what it was.'],
];

function offer([name, hint, text]: (typeof TASK)[number]): Suggestion {
  const [before, fill, after = ''] = text.split(/[{}]/);
  return { label: `/${name}`, hint, insert: `${fill ? before + fill + after : text} `, select: fill };
}
const source = (texts: typeof TASK): Source => ({
  ...firstWord,
  name: 'Begin with a ready text',
  load: async () => texts.map(offer),
  failed: '',
});

/** For the description of a task. */
export const taskTexts = source(TASK);
/** For an answer to the agent of a task. */
export const answerTexts = source(ANSWER);
