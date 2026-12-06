// Список дисциплин года (300px, ширина тянется за правый край): поиск, фильтры «нераспределённые», «с ошибками», «с удалёнными»,
// «помеченные» со счётчиками (вместе — через И), «Показать удалённые». В строке — название,
// распределено/план, преподаватели и значки тех же признаков, всё без обрезки. Стрелки переключают дисциплину.
import { useMemo } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import { AlertTriangle, Flag, Trash2 } from 'lucide-react';
import type { YearDiscipline } from '@/api/types';
import { formatNumber } from '@/lib/format';
import { cx } from '@/lib/cx';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, SearchInput } from '@/ui/fields';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { ResizeHandle, useStoredSize } from '@/ui/resize';
import { CompleteMark, Tag } from '@/ui/StatusBadge';

const col = createColumnHelper<YearDiscipline>();

/** Фамилия из «Иванов И. И.» — в списке дисциплин места мало */
const surname = (name: string) => name.split(' ')[0];

export type ListFilter = { q: string; incomplete: boolean; errors: boolean; withDeleted: boolean; flagged: boolean };

/** Признаки дисциплины под фильтры списка */
const marks = {
  incomplete: (d: YearDiscipline) => !d.isComplete,
  errors: (d: YearDiscipline) => d.hasErrors,
  withDeleted: (d: YearDiscipline) => d.hasDeleted,
  flagged: (d: YearDiscipline) => d.hasFlagged,
};

const filters = [
  { id: 'incomplete', label: 'Нераспр.', title: 'Есть нераспределённые часы' },
  { id: 'errors', label: 'С ошибками', title: 'Есть мягкие ошибки в записях' },
  { id: 'withDeleted', label: 'С удалёнными', title: 'Есть удалённые записи, с распределением или без' },
  { id: 'flagged', label: 'Помеченные', title: 'Есть помеченные записи' },
] as const;

export function filterDisciplines(list: YearDiscipline[], f: ListFilter) {
  const q = f.q.trim().toLowerCase();
  return list.filter((d) => (!q || d.name.toLowerCase().includes(q)) && filters.every(({ id }) => !f[id] || marks[id](d)));
}

export function DisciplineList({
  data,
  isLoading,
  error,
  onRetry,
  filter,
  onFilterChange,
  showDeleted,
  onShowDeletedChange,
  activeId,
  onActiveChange,
  onOpen,
}: {
  data: YearDiscipline[] | undefined;
  isLoading: boolean;
  error: unknown;
  onRetry: () => void;
  filter: ListFilter;
  onFilterChange: (f: Partial<ListFilter>) => void;
  showDeleted: boolean;
  onShowDeletedChange: (v: boolean) => void;
  activeId: string | null;
  onActiveChange: (id: string) => void;
  onOpen: (id: string) => void;
}) {
  const [width, setWidth] = useStoredSize('disciplines-list');
  const rows = useMemo(() => (data ? filterDisciplines(data, filter) : undefined), [data, filter]);
  const counts = useMemo(
    () => Object.fromEntries(filters.map(({ id }) => [id, data?.filter(marks[id]).length ?? 0])) as Record<keyof typeof marks, number>,
    [data],
  );

  const columns = useMemo(
    () => [
      col.display({
        id: 'item',
        meta: { wrap: true },
        cell: ({ row: { original: d } }) => (
          <div className="flex min-w-0 flex-col py-1">
            <div className="flex min-w-0 items-start gap-2">
              <span className={cx('min-w-0 flex-1', d.deletedAt && 'text-muted line-through')}>{d.name}</span>
              <span className="tnum shrink-0 pt-0.5 text-sm" title="Распределено / план">
                {formatNumber(d.distributedHoursTotal)}
                <span className="text-muted">/{formatNumber(d.planHoursTotal)}</span>
              </span>
              <span className="flex shrink-0 items-center gap-0.5 pt-0.5">
                {d.hasDeleted && (
                  <span className="flex text-muted" title="Есть удалённые записи">
                    <Icon as={Trash2} size={12} aria-label="Есть удалённые записи" aria-hidden={false} />
                  </span>
                )}
                {d.hasFlagged && (
                  <Tag tone="flag" title="Есть помеченные записи" className="px-0.5">
                    <Icon as={Flag} size={12} aria-label="Есть помеченные записи" aria-hidden={false} />
                  </Tag>
                )}
                {d.hasErrors ? (
                  <Tag tone="warn" title="Есть мягкие ошибки в записях" className="px-0.5">
                    <Icon as={AlertTriangle} size={12} aria-label="Есть ошибки" aria-hidden={false} />
                  </Tag>
                ) : (
                  // без живых записей (только удалённые) распределять нечего - не ✓
                  d.isComplete && d.planHoursTotal > 0 && <CompleteMark />
                )}
              </span>
            </div>
            <div className="text-sm text-muted">{d.teachers.map((t) => surname(t.name)).join(', ') || 'не назначены'}</div>
          </div>
        ),
      }),
    ],
    [],
  );

  return (
    <div className="relative flex shrink-0" style={{ width: width ?? 300 }}>
      <Panel
        as="aside"
        aria-label="Дисциплины"
        title="Дисциплины"
        meta={data ? formatNumber(data.length) : undefined}
        className="w-full border-r border-r-border"
        bodyClassName="min-h-0 flex-1"
        toolbar={
          <div className="flex w-full flex-col gap-2">
            <SearchInput value={filter.q} onChange={(q) => onFilterChange({ q })} placeholder="Поиск дисциплины" />
            <div className="grid grid-cols-2 gap-x-3 gap-y-1" role="group" aria-label="Фильтры дисциплин">
              {filters.map((f) => (
                <span key={f.id} title={f.title} className="whitespace-nowrap">
                  <Checkbox isSelected={filter[f.id]} onChange={(v) => onFilterChange({ [f.id]: v })}>
                    {f.label} <span className="tnum text-muted">{counts[f.id]}</span>
                  </Checkbox>
                </span>
              ))}
            </div>
            <span title="Удалённые записи без распределения и дисциплины, у которых остались только такие записи. Удалённые записи с распределением видны всегда: это ошибка">
              <Checkbox isSelected={showDeleted} onChange={onShowDeletedChange}>
                Показать удалённые
              </Checkbox>
            </span>
          </div>
        }
      >
        <DataTable
          label="Список дисциплин"
          data={rows}
          columns={columns}
          getRowId={(d) => d.id}
          isLoading={isLoading}
          error={error}
          onRetry={onRetry}
          empty={data?.length ? 'Нет дисциплин по фильтру' : 'В году нет дисциплин'}
          hideHeader
          rowHeight={44}
          activeId={activeId}
          onActiveChange={onActiveChange}
          onOpen={onOpen}
          rowMarker={(d) => (!d.isComplete && !d.deletedAt ? 'warn' : null)}
        />
      </Panel>
      <ResizeHandle
        axis="x"
        className="-right-0.5"
        min={240}
        max={720}
        label="Ширина списка дисциплин"
        start={() => width ?? 300}
        onResize={setWidth}
        onReset={() => setWidth(undefined)}
      />
    </div>
  );
}
