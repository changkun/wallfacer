import { expect, it } from 'vitest';
import { plainText } from './plainText';

it('leaves the words of a Markdown text', () => {
  expect(plainText('## Done\n\n- `pkg/greet.go` holds **it**\n- [x] see [the docs](https://a.b/c_d)\n\n> _well_ done')).toBe(
    'Done pkg/greet.go holds it see the docs well done');
  expect(plainText('Run:\n```sh\nmake test\n```\n---\n1. one\n2) two')).toBe('Run: make test one two');
  expect(plainText('| a | b |\n|---|:-:|\n| 1 | 2 |')).toBe('a b 1 2');
});

it('leaves out the source of a diagram', () => {
  expect(plainText('The flow:\n```mermaid\ngraph LR\n A --> B\n```\nIs that right?')).toBe('The flow: Is that right?');
  expect(plainText('Cut off:\n```mermaid\ngraph LR')).toBe('Cut off:');
});

it('leaves characters that are no marks', () => {
  expect(plainText('2 * 3 * 4, snake_case_name and a_b - c')).toBe('2 * 3 * 4, snake_case_name and a_b - c');
  expect(plainText('Export it in __init__.py and `__main__`, __not later__')).toBe('Export it in __init__.py and __main__, not later');
  expect(plainText(null)).toBe('');
});
