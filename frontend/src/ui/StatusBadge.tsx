// Метки статусов. Статус никогда не передаётся одним цветом: всегда иконка или текст.
import type { ReactNode } from 'react';
import { AlertTriangle, Check, Flag } from 'lucide-react';
import { cx } from '@/lib/cx';
import { Icon } from './Icon';

type Tone = 'warn' | 'flag' | 'part' | 'outline' | 'muted';

const tones: Record<Tone, string> = {
  warn: 'bg-warn text-on-warn',
  flag: 'bg-flag text-on-flag',
  part: 'bg-tag-part text-on-tag',
  outline: 'border border-border text-text',
  muted: 'border border-border text-muted',
};

/** Тег: 20px высотой, радиус 2px, текст 12/16 */
export function Tag({ tone, children, title, className }: { tone: Tone; children: ReactNode; title?: string; className?: string }) {
  return (
    <span
      title={title}
      className={cx('inline-flex h-5 shrink-0 items-center gap-1 rounded-xs px-1.5 text-sm font-medium whitespace-nowrap', tones[tone], className)}
    >
      {children}
    </span>
  );
}

/** ✓ цвета accent — распределено полностью */
export function CompleteMark({ title = 'Распределено полностью' }: { title?: string }) {
  return (
    <span title={title} className="inline-flex text-accent">
      <Icon as={Check} aria-label={title} aria-hidden={false} />
    </span>
  );
}

/** Метка warn с ⚠ и текстом причины; полный текст — в подсказке */
export function WarnTag({ children, title }: { children: ReactNode; title?: string }) {
  return (
    <Tag tone="warn" title={title}>
      <Icon as={AlertTriangle} size={12} />
      {children}
    </Tag>
  );
}

/** Метка warn без иконки: «осталось N ч» */
export function RemainTag({ children, title }: { children: ReactNode; title?: string }) {
  return (
    <Tag tone="warn" title={title}>
      {children}
    </Tag>
  );
}

/** Пометка flagged */
export function FlagTag({ children, title = 'Помечено: требует внимания' }: { children?: ReactNode; title?: string }) {
  return (
    <Tag tone="flag" title={title}>
      <Icon as={Flag} size={12} />
      {children}
    </Tag>
  );
}

/** Метка формы обучения: «З» заочники (tag-part), «А» аспирантура (контур); у очников метки нет */
export function FormTag({ form }: { form: 'fullTime' | 'partTime' | 'postgraduate' }) {
  if (form === 'partTime')
    return (
      <Tag tone="part" title="Заочная форма" className="px-1">
        З
      </Tag>
    );
  if (form === 'postgraduate')
    return (
      <Tag tone="outline" title="Аспирантура" className="px-1">
        А
      </Tag>
    );
  return null;
}

/** Удалённое: muted, зачёркнуто */
export function Deleted({ children, deleted }: { children: ReactNode; deleted: boolean }) {
  if (!deleted) return <>{children}</>;
  return (
    <span className="text-muted line-through" title="Удалено">
      {children}
    </span>
  );
}

/** Имя связанной сущности (`EntityRef` или объект справочника); удалённая зачёркнута — одинаково везде */
export function RefName({ r }: { r: { name: string; deletedAt: string | null } | null | undefined }) {
  if (!r) return <>?</>;
  return <Deleted deleted={!!r.deletedAt}>{r.name}</Deleted>;
}
