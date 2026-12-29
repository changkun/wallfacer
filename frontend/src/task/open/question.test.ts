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
