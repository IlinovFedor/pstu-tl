// Список дисциплин года (~300px): поиск, фильтры «нераспределённые» и «с ошибками» со счётчиками,
// в строке — название, распределено/план, преподаватели и статус. Стрелки переключают дисциплину.
import { useMemo } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import { AlertTriangle } from 'lucide-react';
import type { YearDiscipline } from '@/api/types';
import { formatNumber } from '@/lib/format';
import { cx } from '@/lib/cx';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, SearchInput } from '@/ui/fields';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { CompleteMark, Tag } from '@/ui/StatusBadge';

const col = createColumnHelper<YearDiscipline>();

/** Фамилия из «Иванов И. И.» — в списке дисциплин места мало */
const surname = (name: string) => name.split(' ')[0];

export type ListFilter = { q: string; incomplete: boolean; errors: boolean };

export function filterDisciplines(list: YearDiscipline[], f: ListFilter) {
  const q = f.q.trim().toLowerCase();
  return list.filter(
    (d) => (!q || d.name.toLowerCase().includes(q)) && (!f.incomplete || !d.isComplete) && (!f.errors || d.hasErrors),
  );
}

export function DisciplineList({
  data,
  isLoading,
  error,
  onRetry,
  filter,
  onFilterChange,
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
  activeId: string | null;
  onActiveChange: (id: string) => void;
  onOpen: (id: string) => void;
}) {
  const rows = useMemo(() => (data ? filterDisciplines(data, filter) : undefined), [data, filter]);
  const counts = useMemo(
    () => ({
      incomplete: data?.filter((d) => !d.isComplete).length ?? 0,
      errors: data?.filter((d) => d.hasErrors).length ?? 0,
    }),
    [data],
  );

  const columns = useMemo(
    () => [
      col.display({
        id: 'item',
        cell: ({ row: { original: d } }) => (
          <div className="flex min-w-0 flex-col py-1" title={d.name}>
            <div className="flex min-w-0 items-center gap-2">
              <span className={cx('min-w-0 flex-1 truncate', d.deletedAt && 'text-muted line-through')}>{d.name}</span>
              <span className="tnum shrink-0 text-sm" title="Распределено / план">
                {formatNumber(d.distributedHoursTotal)}
                <span className="text-muted">/{formatNumber(d.planHoursTotal)}</span>
              </span>
              <span className="flex w-4 shrink-0 justify-center">
                {d.hasErrors ? (
                  <Tag tone="warn" title="Есть мягкие ошибки в записях" className="px-0.5">
                    <Icon as={AlertTriangle} size={12} aria-label="Есть ошибки" aria-hidden={false} />
                  </Tag>
                ) : d.isComplete ? (
                  <CompleteMark />
                ) : null}
              </span>
            </div>
            <div className="truncate text-sm text-muted">{d.teachers.map((t) => surname(t.name)).join(', ') || 'не назначены'}</div>
          </div>
        ),
      }),
    ],
    [],
  );

  return (
    <Panel
      as="aside"
      aria-label="Дисциплины"
      title="Дисциплины"
      meta={data ? formatNumber(data.length) : undefined}
      className="w-[300px] shrink-0 border-r border-r-border"
      bodyClassName="min-h-0 flex-1"
      toolbar={
        <div className="flex w-full flex-col gap-2">
          <SearchInput value={filter.q} onChange={(q) => onFilterChange({ q })} placeholder="Поиск дисциплины" />
          <div className="flex items-center gap-4">
            <Checkbox isSelected={filter.incomplete} onChange={(v) => onFilterChange({ incomplete: v })}>
              Нераспр. <span className="tnum text-muted">{counts.incomplete}</span>
            </Checkbox>
            <Checkbox isSelected={filter.errors} onChange={(v) => onFilterChange({ errors: v })}>
              С ошибками <span className="tnum text-muted">{counts.errors}</span>
            </Checkbox>
          </div>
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
  );
}
