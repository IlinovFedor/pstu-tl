// Слева: таблица операций (новые сверху) с фильтрами по виду и автору.
import { useMemo, type Ref } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import type { LogSetFeedItem } from '@/api/queries/log';
import type { LogSetKind } from '@/api/types';
import { formatNumber } from '@/lib/format';
import { logSetKindLabel } from '@/lib/labels';
import { Button } from '@/ui/Button';
import { DataTable } from '@/ui/DataTable';
import { ErrorState, SkeletonRows } from '@/ui/DataState';
import { Select } from '@/ui/fields';
import { Panel } from '@/ui/Panel';
import { logKinds, logTime } from './view';
import { RefName } from '@/ui/StatusBadge';

const col = createColumnHelper<LogSetFeedItem>();

const columns = [
  col.accessor((o) => logTime(o.id), { id: 'time', header: 'Время', size: 136, meta: { className: 'tnum' } }),
  col.accessor((o) => o.author.name, { id: 'author', header: 'Автор', cell: (c) => <RefName r={c.row.original.author} /> }),
  col.accessor((o) => logSetKindLabel[o.kind], { id: 'kind', header: 'Вид', size: 180 }),
  col.accessor('changesCount', {
    header: 'Измен.',
    size: 72,
    meta: { align: 'right', headerTitle: 'Число изменённых сущностей' },
    cell: (c) => formatNumber(c.getValue()),
  }),
];

export type FeedFilter = { kind?: LogSetKind; author?: string };

export function LogFeed({
  title,
  data,
  error,
  onRetry,
  filter,
  onFilterChange,
  activeId,
  onActiveChange,
  onOpen,
  tableRef,
}: {
  title: string;
  data: LogSetFeedItem[] | undefined;
  error: unknown;
  onRetry: () => void;
  filter: FeedFilter;
  onFilterChange: (f: FeedFilter) => void;
  activeId: string | null;
  onActiveChange: (id: string | undefined) => void;
  onOpen: () => void;
  tableRef: Ref<HTMLDivElement>;
}) {
  const rows = useMemo(
    () => data?.filter((o) => (!filter.kind || o.kind === filter.kind) && (!filter.author || o.author.id === filter.author)),
    [data, filter.kind, filter.author],
  );
  const authors = useMemo(() => {
    const byId = new Map(data?.map((o) => [o.author.id, o.author.name]));
    return [...byId].map(([id, label]) => ({ id, label })).sort((a, b) => a.label.localeCompare(b.label, 'ru'));
  }, [data]);
  const filtered = !!(filter.kind || filter.author);
  const reset = () => onFilterChange({ kind: undefined, author: undefined });

  return (
    <Panel
      as="aside"
      aria-label={title}
      title={title}
      meta={rows && <span className="tnum">{formatNumber(rows.length)}</span>}
      className="w-[560px] shrink-0 border-r border-r-border"
      bodyClassName="min-h-0 flex-1"
      toolbar={
        <>
          <Select
            label="Вид операции"
            className="w-52"
            value={filter.kind ?? 'all'}
            onChange={(k) => onFilterChange({ ...filter, kind: k === 'all' ? undefined : (k as LogSetKind) })}
            options={[{ id: 'all', label: 'Все виды' }, ...logKinds.map((k) => ({ id: k as string, label: logSetKindLabel[k] }))]}
          />
          <Select
            label="Автор"
            className="w-48"
            value={filter.author ?? 'all'}
            onChange={(a) => onFilterChange({ ...filter, author: a === 'all' ? undefined : a })}
            options={[{ id: 'all', label: 'Все авторы' }, ...authors]}
          />
          {filtered && (
            <Button variant="quiet" onPress={reset}>
              Сбросить
            </Button>
          )}
        </>
      }
    >
      <div ref={tableRef} className="h-full min-h-0">
        {/* DataTable без data зацикливает рендер, поэтому монтируется только с данными */}
        {rows ? (
          <DataTable
            label="Операции"
            data={rows}
            columns={columns}
            getRowId={(o) => o.id}
            empty={filtered ? 'Нет операций по фильтру' : 'Операций пока нет'}
            activeId={activeId}
            onActiveChange={onActiveChange}
            onOpen={onOpen}
            onEscape={() => onActiveChange(undefined)}
          />
        ) : error ? (
          <ErrorState error={error} onRetry={onRetry} />
        ) : (
          <SkeletonRows rows={10} />
        )}
      </div>
    </Panel>
  );
}
