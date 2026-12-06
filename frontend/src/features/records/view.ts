// Представление записи: подписи групп и назначений, остаток, фильтр и порядок. Общее для «Дисциплин» и «Преподавателей».
import { useMemo } from 'react';
import { useCatalog } from '@/api/queries/common';
import type { GroupType, RecordResponse, Subgroup } from '@/api/types';
import { formatHours } from '@/lib/format';
import { recordTypeLabel, recordTypes, recordTypeShort, subgroupLabel } from '@/lib/labels';

/** Тип группы по id — из справочника групп (тип есть только там); undefined, пока справочник грузится */
export function useGroupTypes(): (groupId: string) => GroupType | undefined {
  const groups = useCatalog('groups', true);
  return useMemo(() => {
    const m = new Map<string, GroupType>();
    for (const g of groups.data ?? []) m.set(g.id, g.groupType);
    return (id: string) => m.get(id);
  }, [groups.data]);
}

/** «1» / «2» — подгруппа в своём столбце; у обеих подгрупп пусто */
export const subgroupShort = (s: Subgroup) => (s === 0 ? '' : String(s));

/** «АСУ-23-1б · подгр. 1 · Лаб · 32 ч» — заголовок панели записи */
export function recordTitle(r: RecordResponse): string {
  const groups = r.groups.map((g) => g.group.name).join(', ');
  const sub = r.subgroup ? ` · ${subgroupLabel[r.subgroup]}` : '';
  return `${groups || 'без групп'}${sub} · ${recordTypeShort[r.recordType]} · ${formatHours(r.hours)}`;
}

/** «Иванов И. И. 36 ч доп» */
export function assignmentLabel(t: RecordResponse['teachers'][number]): string {
  return `${t.teacher?.name ?? '?'} ${formatHours(t.hours)}${t.isExtra ? ' доп' : ''}`;
}

/** Остаток к распределению: план минус распределено; отрицательный — перераспределение */
export const remainder = (r: Pick<RecordResponse, 'hours' | 'distributedHours'>) => r.hours - r.distributedHours;

/** Текстовый фильтр записей по группе, виду и преподавателю (и дисциплине, если показана) */
export function matchRecord(r: RecordResponse, q: string): boolean {
  const s = q.trim().toLowerCase();
  if (!s) return true;
  const hay = [
    r.discipline.name,
    ...r.groups.map((g) => g.group.name),
    recordTypeShort[r.recordType],
    recordTypeLabel[r.recordType],
    ...r.teachers.map((t) => t.teacher?.name ?? ''),
  ]
    .join(' ')
    .toLowerCase();
  return s.split(/\s+/).every((w) => hay.includes(w));
}

const typeOrder = new Map(recordTypes.map((t, i) => [t, i]));

/** Удалённые записи — общим блоком внизу списка */
export const deletedLast = (a: RecordResponse, b: RecordResponse) => Number(!!a.deletedAt) - Number(!!b.deletedAt);

/** Порядок записей: семестр, вид как в шахматке, группа, подгруппа */
export function compareRecords(a: RecordResponse, b: RecordResponse): number {
  return (
    a.term - b.term ||
    (typeOrder.get(a.recordType) ?? 0) - (typeOrder.get(b.recordType) ?? 0) ||
    (a.groups[0]?.group.name ?? '').localeCompare(b.groups[0]?.group.name ?? '', 'ru') ||
    a.subgroup - b.subgroup
  );
}

/** Быстрые выборы записей: все, нераспределённые, Лаб+Пр+КСР, с ошибками */
export const quickSelects = [
  { id: 'all', label: 'Все', test: () => true },
  { id: 'incomplete', label: 'Нераспр.', title: 'Нераспределённые', test: (r: RecordResponse) => !r.deletedAt && r.distributedHours < r.hours },
  {
    id: 'lpk',
    label: 'Лаб+Пр+КСР',
    title: 'Лабораторные, практики и КСР',
    test: (r: RecordResponse) => r.recordType === 'lab' || r.recordType === 'practice' || r.recordType === 'ksr',
  },
  { id: 'errors', label: 'С ошибками', test: (r: RecordResponse) => r.issues.length > 0 },
] as const;
