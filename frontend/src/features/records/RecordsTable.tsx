// Таблица записей: чекбокс, (дисциплина), группы с подгруппой и меткой формы, студенты, семестр, вид,
// распределено/план, назначения, статус. Общая для «Дисциплин» и «Преподавателей». Записи приходят
// с удалёнными внизу (view.deletedLast), блок удалённых отделён линией.
import { useMemo } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import type { RecordResponse } from '@/api/types';
import { formatHours, formatNumber } from '@/lib/format';
import { recordIssueShort, recordIssueText, recordTypeLabel, recordTypeShort, subgroupLabel } from '@/lib/labels';
import { cx } from '@/lib/cx';
import { DataTable } from '@/ui/DataTable';
import { CompleteMark, FlagTag, FormTag, RefName, RemainTag, Tag, WarnTag } from '@/ui/StatusBadge';
import { assignmentLabel, remainder, subgroupShort, useGroupForms } from './view';

const col = createColumnHelper<RecordResponse>();

export function RecordsTable({
  records,
  isLoading,
  error,
  onRetry,
  showDiscipline,
  activeId,
  onActiveChange,
  onOpen,
  onEscape,
  selected,
  onSelectedChange,
  empty,
  emptyAction,
}: {
  records: RecordResponse[] | undefined;
  isLoading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  /** Колонка «Дисциплина» — на экране преподавателя */
  showDiscipline?: boolean;
  activeId: string | null;
  onActiveChange: (id: string) => void;
  onOpen?: (id: string) => void;
  onEscape?: () => void;
  selected: ReadonlySet<string>;
  onSelectedChange: (s: Set<string>) => void;
  empty?: string;
  emptyAction?: React.ReactNode;
}) {
  const formOf = useGroupForms();
  const firstDeleted = useMemo(() => {
    const i = records?.findIndex((r) => r.deletedAt) ?? -1;
    return i > 0 ? records![i].id : undefined;
  }, [records]);

  const columns = useMemo(
    () => [
      ...(showDiscipline
        ? [
            col.accessor((r) => r.discipline.name, {
              id: 'discipline',
              header: 'Дисциплина',
              size: 280,
              meta: { wrap: true },
              cell: (c) => (
                <Struck on={!!c.row.original.deletedAt}>
                  <RefName r={c.row.original.discipline} />
                </Struck>
              ),
            }),
          ]
        : []),
      col.accessor((r) => [...r.groups.map((g) => g.group.name), r.subgroup ? subgroupLabel[r.subgroup] : ''].filter(Boolean).join('\n'), {
        id: 'groups',
        header: 'Группы',
        size: 160,
        meta: { wrap: true },
        cell: (c) => {
          const r = c.row.original;
          if (!r.groups.length) return <span className="text-muted">без групп</span>;
          return (
            <Lines>
              {r.groups.map((g, i) => (
                <span key={g.group.id} className="flex min-w-0 items-center gap-1">
                  <Struck on={!!r.deletedAt}>
                    <RefName r={g.group} />
                    {r.subgroup !== 0 && i === r.groups.length - 1 && <span className="text-muted"> {subgroupShort(r.subgroup)}</span>}
                  </Struck>
                  <FormTag form={formOf(g.group.id)} />
                </span>
              ))}
            </Lines>
          );
        },
      }),
      col.accessor('students', {
        header: 'Студ.',
        size: 52,
        meta: { align: 'right', headerTitle: 'Количество студентов' },
        cell: (c) => formatNumber(c.getValue()),
      }),
      col.accessor('term', { header: 'Сем', size: 44, meta: { align: 'center', headerTitle: 'Семестр' } }),
      col.accessor('recordType', {
        header: 'Вид',
        size: 72,
        cell: (c) => <span title={recordTypeLabel[c.getValue()]}>{recordTypeShort[c.getValue()]}</span>,
      }),
      col.accessor('hours', {
        header: 'Часы',
        size: 84,
        meta: { align: 'right', headerTitle: 'Распределено / план' },
        cell: (c) => {
          const r = c.row.original;
          return (
            <span title={`Распределено ${formatHours(r.distributedHours)} из ${formatHours(r.hours)}`}>
              <span className={cx(r.distributedHours !== r.hours && 'font-medium')}>{formatNumber(r.distributedHours)}</span>
              <span className="text-muted">/{formatNumber(r.hours)}</span>
            </span>
          );
        },
      }),
      col.accessor((r) => r.teachers.map(assignmentLabel).join('\n'), {
        id: 'teachers',
        header: 'Преподаватели',
        size: 190,
        meta: { wrap: true },
        cell: (c) => {
          const r = c.row.original;
          if (!r.teachers.length) return <span className="text-muted">—</span>;
          return (
            <Lines>
              {r.teachers.map((t, i) => (
                <span key={t.teacherId + i}>
                  <RefName r={t.teacher} /> <span className="tnum">{formatNumber(t.hours)}</span>
                  {t.isExtra && <span className="text-muted"> доп</span>}
                </span>
              ))}
            </Lines>
          );
        },
      }),
      col.display({
        id: 'status',
        header: 'Статус',
        size: 168,
        meta: { wrap: true },
        cell: (c) => <RecordStatus r={c.row.original} />,
      }),
    ],
    [showDiscipline, formOf],
  );

  return (
    <DataTable
      label="Записи"
      data={records}
      columns={columns}
      getRowId={(r) => r.id}
      isLoading={isLoading}
      error={error}
      onRetry={onRetry}
      empty={empty ?? 'Записей нет'}
      emptyAction={emptyAction}
      activeId={activeId}
      onActiveChange={onActiveChange}
      onOpen={onOpen}
      onEscape={onEscape}
      selectable
      alignTop
      selected={selected}
      onSelectedChange={onSelectedChange}
      rowMarker={(r) => (r.issues.length ? 'warn' : null)}
      rowClassName={(r) => cx(r.deletedAt && 'text-muted', r.id === firstDeleted && '[&>td]:border-t-2 [&>td]:border-t-rule')}
    />
  );
}

function Struck({ on, children }: { on: boolean; children: React.ReactNode }) {
  return <span className={cx('min-w-0', on && 'line-through')}>{children}</span>;
}

/** Список в ячейке: элемент на строку, ничего не обрезается */
function Lines({ children }: { children: React.ReactNode }) {
  return <span className="flex min-w-0 flex-col">{children}</span>;
}

/** Статус записи: удалена, ✓, «ост. N ч», мягкие ошибки, пометка. Никогда не только цветом */
export function RecordStatus({ r }: { r: RecordResponse }) {
  const rest = remainder(r);
  return (
    <span className="flex flex-wrap items-center gap-1">
      {r.deletedAt && <Tag tone="muted">удалена</Tag>}
      {!r.deletedAt && r.isComplete && <CompleteMark />}
      {!r.deletedAt && rest > 0 && <RemainTag title={`Осталось распределить ${formatHours(rest)}`}>ост. {formatHours(rest)}</RemainTag>}
      {r.issues.map((i) => (
        <WarnTag key={i} title={recordIssueText[i]}>
          {i === 'overDistributed' ? `+${formatHours(-rest)}` : recordIssueShort[i]}
        </WarnTag>
      ))}
      {r.flagged && <FlagTag />}
    </span>
  );
}
