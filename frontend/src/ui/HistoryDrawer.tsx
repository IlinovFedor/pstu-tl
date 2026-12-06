// История сущности: выезжающая справа панель 480px со списком `*LogEntry` (новые сверху).
// Каждая операция — автор, время, вид и было → стало по полям (LogChangeView). Esc закрывает и возвращает фокус в таблицу.
// Панель немодальная, но role=dialog: пока фокус в ней, глобальные клавиши экрана (← → преподавателя) не действуют.
import { useEffect, useRef } from 'react';
import { X } from 'lucide-react';
import type { LogEntry } from '@/api/types';
import { formatDateTime, timeFromUuidV7 } from '@/lib/format';
import { logSetKindLabel } from '@/lib/labels';
import { IconButton } from './Button';
import { EmptyState, ErrorState, SkeletonRows } from './DataState';
import { returnFocusToGrid } from './focus';
import { Icon } from './Icon';
import { LogChangeView } from './LogChangeView';
import { RefName } from './StatusBadge';

export function HistoryDrawer({
  isOpen,
  onClose,
  title,
  entries,
  isLoading,
  error,
  onRetry,
}: {
  isOpen: boolean;
  onClose: () => void;
  /** «История · Базы данных, ЭТФ АСУ-23-1б» */
  title: string;
  entries: LogEntry[] | undefined;
  isLoading?: boolean;
  error?: unknown;
  onRetry?: () => void;
}) {
  const ref = useRef<HTMLElement>(null);
  const close = () => {
    onClose();
    returnFocusToGrid();
  };
  useEffect(() => {
    if (isOpen) ref.current?.focus();
  }, [isOpen]);
  if (!isOpen) return null;
  const list = entries ? [...entries].reverse() : undefined;
  return (
    <aside
      ref={ref}
      tabIndex={-1}
      role="dialog"
      aria-label={title}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          close();
        }
      }}
      className="fixed top-10 right-0 bottom-0 z-40 flex w-[480px] flex-col border-l border-border bg-bg outline-none"
    >
      <header className="flex h-10 shrink-0 items-center gap-2 border-t border-rule px-3">
        <h2 className="min-w-0 flex-1 truncate text-md font-bold">{title}</h2>
        <IconButton label="Закрыть (Esc)" onPress={close}>
          <Icon as={X} />
        </IconButton>
      </header>
      <div className="scroll-y min-h-0 flex-1">
        {isLoading && !list && <SkeletonRows rows={6} height={56} />}
        {error != null && !list && <ErrorState error={error} onRetry={onRetry} />}
        {list && !list.length && <EmptyState>Операций с этой сущностью нет</EmptyState>}
        {list?.map((e) => (
          <article key={e.logSet.id + e.entity.id} className="border-b border-border px-3 py-2">
            <div className="mb-1 flex items-baseline gap-2 text-sm">
              <span className="tnum text-muted">{formatDateTime(timeFromUuidV7(e.logSet.id))}</span>
              <span className="font-medium">{logSetKindLabel[e.logSet.kind]}</span>
              <span className="ml-auto truncate text-muted">
                <RefName r={e.logSet.author} />
              </span>
            </div>
            <LogChangeView change={e} />
          </article>
        ))}
      </div>
    </aside>
  );
}
