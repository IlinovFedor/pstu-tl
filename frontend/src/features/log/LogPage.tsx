// Лента операций года (`yearId`) или справочников (`yearId = null`). Выбранная операция и фильтры — в URL.
import { useRef } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useLogSets } from '@/api/queries/log';
import { EmptyState } from '@/ui/DataState';
import { Panel } from '@/ui/Panel';
import { LogDetail } from './LogDetail';
import { LogFeed } from './LogFeed';
import type { LogSearch } from './search';

export function LogPage({ yearId, search }: { yearId: string | null; search: LogSearch }) {
  const navigate = useNavigate();
  const feed = useLogSets(yearId);
  const table = useRef<HTMLDivElement>(null);
  const detail = useRef<HTMLDivElement>(null);

  const setSearch = (p: LogSearch) => void navigate({ to: '.', search: { ...search, ...p }, replace: true });
  const focusTable = () => table.current?.querySelector<HTMLElement>('[role=grid]')?.focus();

  return (
    <div className="flex h-full min-h-0">
      <LogFeed
        title={yearId ? 'Журнал года' : 'Журнал справочников'}
        data={feed.data}
        error={feed.error}
        onRetry={() => void feed.refetch()}
        filter={{ kind: search.kind, author: search.author }}
        onFilterChange={setSearch}
        activeId={search.op ?? null}
        onActiveChange={(op) => setSearch({ op })}
        onOpen={() => detail.current?.focus()}
        tableRef={table}
      />
      {search.op ? (
        <LogDetail
          key={search.op}
          yearId={yearId}
          logSetId={search.op}
          feed={feed.data}
          // новая операция должна быть видна в ленте, поэтому фильтры снимаются
          onReverted={(op) => setSearch({ op, kind: undefined, author: undefined })}
          onBack={focusTable}
          bodyRef={detail}
        />
      ) : (
        <Panel title="Операция" className="min-w-0 flex-1">
          <EmptyState>Выберите операцию в ленте: стрелками или мышью, Enter переводит фокус в изменения.</EmptyState>
        </Panel>
      )}
    </div>
  );
}
