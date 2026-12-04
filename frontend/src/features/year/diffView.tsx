// Строки сравнения: статус, порядок, разница часов.
import { Minus, Plus } from 'lucide-react';
import type { operations } from '@/api/schema';
import { Icon } from '@/ui/Icon';
import { Tag } from '@/ui/StatusBadge';

export type DiffRow = operations['GetDiffs']['responses'][200]['content']['application/json']['rows'][number];
export type DiffStatus = DiffRow['status'];

export const diffStatuses: DiffStatus[] = ['added', 'removed', 'kept'];

/** Подписи из брифа; в lib/labels.ts их нет («Нужно в общем») */
export const diffStatusLabel: Record<DiffStatus, string> = {
  added: 'добавлена',
  removed: 'убрана',
  kept: 'без изменений',
};

export const rowId = (r: DiffRow) => `${r.discipline.id}:${r.term}`;

export function DiffStatusTag({ status }: { status: DiffStatus }) {
  if (status === 'kept') return <span className="text-sm text-muted">{diffStatusLabel.kept}</span>;
  return (
    <Tag tone={status === 'added' ? 'outline' : 'muted'}>
      <Icon as={status === 'added' ? Plus : Minus} size={12} />
      {diffStatusLabel[status]}
    </Tag>
  );
}
