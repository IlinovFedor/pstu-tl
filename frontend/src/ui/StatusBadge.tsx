// Метки статусов. Статус никогда не передаётся одним цветом: всегда иконка или текст.
import type { ReactNode } from 'react';
import { AlertTriangle, Check, Flag } from 'lucide-react';
import type { GroupType, StudyForm } from '@/api/types';
import { cx } from '@/lib/cx';
import { groupTypeShort, studyFormLabel, studyFormOf } from '@/lib/labels';
import { Icon } from './Icon';

type Tone = 'warn' | 'flag' | 'part' | 'pg' | 'outline' | 'muted';

const tones: Record<Tone, string> = {
  warn: 'bg-warn text-on-warn',
  flag: 'bg-flag text-on-flag',
  part: 'bg-tag-part text-on-tag',
  pg: 'bg-tag-pg text-on-tag-pg',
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

/** Тип группы («б», «бз», «асп») перед её названием. Цвет — по форме обучения: очники контуром,
 *  заочники tag-part, аспирантура tag-pg. Ширина постоянная, чтобы названия в столбце шли ровно;
 *  пока тип неизвестен (справочник грузится), на месте метки пусто той же ширины */
export function GroupTypeTag({ type }: { type: GroupType | undefined }) {
  if (!type) return <span className="w-10 shrink-0" aria-hidden />;
  const form = studyFormOf(type);
  return (
    <Tag tone={formTone[form]} title={studyFormLabel[form]} className="w-10 justify-center">
      {groupTypeShort[type]}
    </Tag>
  );
}

const formTone: Record<StudyForm, Tone> = { fullTime: 'outline', partTime: 'part', postgraduate: 'pg' };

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
