// Names of models that the model fields suggest, newest first. Another address
// than the vendor's own has models of its own, so nothing is suggested for it.

export const CLAUDE_MODELS = [
  'claude-opus-5-6',
  'claude-fable-5-2',
  'claude-sonnet-5-6',
  'claude-haiku-5-5',
  'claude-opus-5',
  'claude-sonnet-5',
  'claude-opus-4-8',
  'claude-opus-4-7',
  'claude-opus-4-6',
  'claude-sonnet-4-6',
  'claude-haiku-4-5',
];

export const CODEX_MODELS = [
  'gpt-5-codex',
  'gpt-5',
  'gpt-5-mini',
  'gpt-4.1',
  'gpt-4.1-mini',
  'o4-mini',
  'o3-mini',
];

function isAnthropicDefault(url: string): boolean {
  return !url || url.includes('anthropic.com');
}
function isOpenAIDefault(url: string): boolean {
  return !url || url.includes('openai.com');
}

/** Suggestions to surface for a Claude-style base_url. */
export function claudeModelsFor(baseUrl: string): string[] {
  return isAnthropicDefault(baseUrl) ? CLAUDE_MODELS : [];
}

/** Suggestions to surface for a Codex / OpenAI-style base_url. */
export function codexModelsFor(baseUrl: string): string[] {
  return isOpenAIDefault(baseUrl) ? CODEX_MODELS : [];
}
