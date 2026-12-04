// Иконки lucide: 16px, толщина 1.75 (ui-rules.md, «Стек»). Используйте Icon, а не lucide напрямую.
import type { LucideIcon, LucideProps } from 'lucide-react';

export function Icon({ as: C, size = 16, ...rest }: { as: LucideIcon } & LucideProps) {
  return <C size={size} strokeWidth={1.75} aria-hidden {...rest} />;
}
