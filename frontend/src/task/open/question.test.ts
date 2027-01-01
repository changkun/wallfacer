import { expect, test } from 'vitest';
import { askedIn } from './question';

const text = (...parts: string[]) => parts.join('\n\n');

test('an answer that ends with a question is parted before the paragraph that asks', () => {
  expect(askedIn(text('It prints the week.', 'The running entry counts too. Shall I leave it out?'))).toEqual({ before: 'It prints the week.', question: 'The running entry counts too. Shall I leave it out?' });
  expect(askedIn('Shall I begin?')).toEqual({ before: '', question: 'Shall I begin?' });
});

test('the choices that follow belong to the question, and an empty line in code parts nothing', () => {
  const code = '```sh\nwhat?\n\nls\n```';
  expect(askedIn(text('Two ways.', code, 'Which one?', '- A file\n- A database'))).toEqual({ before: text('Two ways.', code), question: text('Which one?', '- A file\n- A database') });
});

test('one that asks nothing at its end is not parted', () => {
  expect([askedIn(text('Is it fast?', 'It takes 40 ms.')), askedIn(null), askedIn('')]).toEqual([null, null, null]);
});

test('what an agent says that it asks is found where it asks it, with the choice that it recommends', () => {
  const asked = text('Which one?', '1. A file\n2. A database', 'I would take the file.');
  expect(askedIn(text('Two ways.', asked))).toBeNull();
  expect(askedIn(text('Two ways.', asked), 'A file or a database?')).toEqual({ before: 'Two ways.', question: asked });
  expect(askedIn(text('Two ways.', 'Tell me which.'), 'A file or a database?')).toEqual({ before: text('Two ways.', 'Tell me which.'), question: 'A file or a database?' });
  expect(askedIn(null, 'A file or a database?')).toEqual({ before: '', question: 'A file or a database?' });
});
