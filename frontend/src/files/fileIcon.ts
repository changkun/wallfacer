import type { IconName } from '../ui/icons';

const KINDS: [IconName, RegExp][] = [
  ['image', /\.(png|jpe?g|gif|svg|webp|avif|ico|bmp)$/i],
  ['plan', /\.(md|mdx|txt|rst|adoc|pdf)$|^(readme|license)/i],
  ['terminal', /\.(sh|bash|zsh|fish|ps1|bat)$/i],
  ['settings', /\.(ya?ml|toml|ini|cfg|conf|env|lock)$|^\.|^(makefile|dockerfile|docker-compose)/i],
];

/** The icon that tells what kind of file has this name. */
export function fileIcon(name: string): IconName {
  return KINDS.find(([, pattern]) => pattern.test(name))?.[0] ?? 'file';
}
