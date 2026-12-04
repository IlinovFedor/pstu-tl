// Представление записи: подписи групп и назначений, остаток, фильтр и порядок. Общее для «Дисциплин» и «Преподавателей».
import { useMemo } from 'react';
import { useCatalog, useTeachers } from '@/api/queries/common';
import type { RecordResponse, StudyForm } from '@/api/types';
import { formatHours } from '@/lib/format';
import { recordTypeLabel, recordTypes, recordTypeShort, studyFormOf, subgroupLabel } from '@/lib/labels';

/** Форма обучения по id группы — из справочника групп (тип группы есть только там) */
export function useGroupForms(): (groupId: string) => StudyForm {
  const groups = useCatalog('groups', true);
  return useMemo(() => {
    const m = new Map<string, StudyForm>();
    for (const g of groups.data ?? []) m.set(g.id, studyFormOf(g.groupType));
    return (id: string) => m.get(id) ?? 'fullTime';
  }, [groups.data]);
}

/** id удалённых преподавателей — их назначения зачёркнуты (issue deletedTeacher) */
export function useDeletedTeachers(): ReadonlySet<string> {
  const teachers = useTeachers();
  return useMemo(() => new Set((teachers.data ?? []).filter((t) => t.deletedAt).map((t) => t.id)), [teachers.data]);
}

/** «п1» / «п2» — подгруппа; у обеих подгрупп пусто */
export const subgroupShort = (s: 0 | 1 | 2) => (s === 0 ? '' : `п${s}`);

/** «АСУ-23-1б · подгр. 1 · Лаб · 32 ч» — заголовок панели записи */
export function recordTitle(r: RecordResponse): string {
  const groups = r.groups.map((g) => g.group.name).join(', ');
  const sub = r.groups.length === 1 && r.groups[0].subgroup ? ` · ${subgroupLabel[r.groups[0].subgroup]}` : '';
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

/** Порядок записей: семестр, вид как в шахматке, группа, подгруппа */
export function compareRecords(a: RecordResponse, b: RecordResponse): number {
  return (
    a.term - b.term ||
    (typeOrder.get(a.recordType) ?? 0) - (typeOrder.get(b.recordType) ?? 0) ||
    (a.groups[0]?.group.name ?? '').localeCompare(b.groups[0]?.group.name ?? '', 'ru') ||
    (a.groups[0]?.subgroup ?? 0) - (b.groups[0]?.subgroup ?? 0)
  );
}

/** Быстрые выборы как в референсе: все, нераспределённые, Лаб+Пр+КСР, с ошибками */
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
