// Общая таблица: TanStack Table + TanStack Virtual.
// - строки от 32px, растут по содержимому; шапка закреплена, прокрутка внутри своей панели;
// - активная строка (та, что открыта в панели): стрелки, PageUp/PageDown, Home/End двигают её, Enter — onOpen;
// - выбор строк: чекбокс, Space переключает выбор активной, Ctrl+A — все, Esc снимает выбор (или onEscape);
// - состояния: скелет при загрузке, ошибка с «Повторить», пустое состояние.
// Колонки: `meta.wrap` — многострочная ячейка (списки, длинные названия) вместо обрезки, `size` — ширина в px (без size колонка тянется), `meta.align: 'right'` — числа, `meta.className` — ячейка.
import { useId, useMemo, useRef, type KeyboardEvent, type ReactNode } from 'react';
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type OnChangeFn,
  type RowData,
  type SortingState,
} from '@tanstack/react-table';
import { useVirtualizer } from '@tanstack/react-virtual';
import { ArrowDown, ArrowUp } from 'lucide-react';
import { cx } from '@/lib/cx';
import { EmptyState, ErrorState, SkeletonRows } from './DataState';
import { Checkbox } from './fields';
import { Icon } from './Icon';

declare module '@tanstack/react-table' {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  interface ColumnMeta<TData extends RowData, TValue> {
    align?: 'left' | 'right' | 'center';
    className?: string;
    /** Подсказка к заголовку колонки */
    headerTitle?: string;
    /** Текст переносится на новые строки вместо обрезки */
    wrap?: boolean;
  }
}

/** Постоянная пустая ссылка: новый `[]` на каждый рендер зацикливает TanStack Table на сбросе состояния */
const NO_ROWS: never[] = [];

export type DataTableProps<T> = {
  data: T[] | undefined;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  columns: ColumnDef<T, any>[];
  getRowId: (row: T) => string;
  /** aria-label таблицы */
  label: string;
  isLoading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  /** Текст пустого состояния */
  empty?: ReactNode;
  emptyAction?: ReactNode;
  activeId?: string | null;
  onActiveChange?: (id: string) => void;
  /** Enter или двойной клик по строке */
  onOpen?: (id: string) => void;
  /** Esc, когда выбор пуст */
  onEscape?: () => void;
  selectable?: boolean;
  selected?: ReadonlySet<string>;
  onSelectedChange?: (s: Set<string>) => void;
  /** Минимальная высота строки: строка растёт по содержимому */
  rowHeight?: number;
  hideHeader?: boolean;
  /** Ячейки прижаты к верху строки: для таблиц с многострочными ячейками */
  alignTop?: boolean;
  /** Полоса 3px слева: warn — у строки есть что поправить. У активной строки полоса accent */
  rowMarker?: (row: T) => 'warn' | null;
  rowClassName?: (row: T) => string | undefined;
  sorting?: SortingState;
  onSortingChange?: OnChangeFn<SortingState>;
  className?: string;
};

export function DataTable<T>({
  data,
  columns,
  getRowId,
  label,
  isLoading,
  error,
  onRetry,
  empty = 'Ничего нет',
  emptyAction,
  activeId,
  onActiveChange,
  onOpen,
  onEscape,
  selectable,
  selected,
  onSelectedChange,
  rowHeight = 32,
  hideHeader,
  alignTop,
  rowMarker,
  rowClassName,
  sorting,
  onSortingChange,
  className,
}: DataTableProps<T>) {
  const domId = useId();
  const scrollRef = useRef<HTMLDivElement>(null);
  const sel = useMemo(() => selected ?? new Set<string>(), [selected]);

  const allColumns = useMemo<ColumnDef<T>[]>(() => {
    if (!selectable) return columns;
    const selectCol: ColumnDef<T> = {
      id: '__select',
      size: 32,
      enableSorting: false,
      header: () => null,
      cell: () => null,
    };
    return [selectCol, ...columns];
  }, [columns, selectable]);

  const table = useReactTable({
    data: data ?? NO_ROWS,
    columns: allColumns,
    getRowId: (r) => getRowId(r),
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    state: sorting ? { sorting } : {},
    onSortingChange,
    enableSorting: !!onSortingChange,
    manualSorting: false,
  });

  const rows = table.getRowModel().rows;
  const ids = useMemo(() => rows.map((r) => r.id), [rows]);
  const activeIndex = activeId ? ids.indexOf(activeId) : -1;

  const virt = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 12,
  });

  const setActive = (i: number) => {
    if (!ids.length) return;
    const idx = Math.max(0, Math.min(ids.length - 1, i));
    onActiveChange?.(ids[idx]);
    virt.scrollToIndex(idx, { align: 'auto' });
  };

  const toggle = (id: string) => {
    const s = new Set(sel);
    if (s.has(id)) s.delete(id);
    else s.add(id);
    onSelectedChange?.(s);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.target !== e.currentTarget) return;
    const page = Math.max(1, Math.floor((scrollRef.current?.clientHeight ?? 320) / rowHeight) - 1);
    switch (e.key) {
      case 'ArrowDown':
        setActive(activeIndex < 0 ? 0 : activeIndex + 1);
        break;
      case 'ArrowUp':
        setActive(activeIndex < 0 ? 0 : activeIndex - 1);
        break;
      case 'PageDown':
        setActive(activeIndex + page);
        break;
      case 'PageUp':
        setActive(activeIndex - page);
        break;
      case 'Home':
        setActive(0);
        break;
      case 'End':
        setActive(ids.length - 1);
        break;
      case ' ':
        if (!selectable || activeIndex < 0) return;
        toggle(ids[activeIndex]);
        break;
      case 'Enter':
        if (activeIndex < 0) return;
        onOpen?.(ids[activeIndex]);
        break;
      case 'Escape':
        if (selectable && sel.size > 0) onSelectedChange?.(new Set());
        else if (onEscape) onEscape();
        else return;
        break;
      default:
        // Ctrl+A по физической клавише: в русской раскладке e.key — «ф»
        if (e.code !== 'KeyA' || !(e.ctrlKey || e.metaKey) || !selectable) return;
        onSelectedChange?.(new Set(ids));
    }
    e.preventDefault();
    e.stopPropagation();
  };

  const allSelected = ids.length > 0 && ids.every((id) => sel.has(id));
  const someSelected = !allSelected && ids.some((id) => sel.has(id));

  const items = virt.getVirtualItems();
  const padTop = items.length ? items[0].start : 0;
  const padBottom = items.length ? virt.getTotalSize() - items[items.length - 1].end : 0;
  const leafs = table.getVisibleLeafColumns();

  let body: ReactNode;
  if (isLoading && !data) body = <SkeletonRows rows={10} height={rowHeight} />;
  else if (error && !data) body = <ErrorState error={error} onRetry={onRetry} />;
  else if (!rows.length) body = <EmptyState action={emptyAction}>{empty}</EmptyState>;

  return (
    <div
      ref={scrollRef}
      role="grid"
      aria-label={label}
      aria-rowcount={rows.length}
      aria-multiselectable={selectable || undefined}
      aria-activedescendant={activeIndex >= 0 ? `${domId}-r${activeIndex}` : undefined}
      tabIndex={0}
      onKeyDown={onKeyDown}
      className={cx('scroll-y relative h-full min-h-0 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2', className)}
    >
      <table className="w-full table-fixed text-base">
        <colgroup>
          {leafs.map((c) => (
            <col key={c.id} style={c.columnDef.size !== undefined ? { width: c.getSize() } : undefined} />
          ))}
        </colgroup>
        {!hideHeader && (
          <thead className="sticky top-0 z-10 bg-surface">
            {table.getHeaderGroups().map((hg) => (
              <tr key={hg.id} role="row">
                {hg.headers.map((h) => {
                  const meta = h.column.columnDef.meta;
                  const sortable = h.column.getCanSort();
                  const dir = h.column.getIsSorted();
                  return (
                    <th
                      key={h.id}
                      role="columnheader"
                      colSpan={h.colSpan}
                      title={meta?.headerTitle}
                      aria-sort={dir === 'asc' ? 'ascending' : dir === 'desc' ? 'descending' : undefined}
                      className={cx(
                        'h-8 truncate border-b border-border px-2 text-sm font-medium text-muted',
                        meta?.align === 'right' ? 'text-right' : meta?.align === 'center' ? 'text-center' : 'text-left',
                      )}
                    >
                      {h.column.id === '__select' ? (
                        <span className="flex items-center justify-center">
                          <Checkbox
                            aria-label="Выбрать все"
                            isSelected={allSelected}
                            isIndeterminate={someSelected}
                            onChange={(v) => onSelectedChange?.(v ? new Set(ids) : new Set())}
                          />
                        </span>
                      ) : sortable ? (
                        <button
                          type="button"
                          tabIndex={-1}
                          className="inline-flex max-w-full items-center gap-1 hover:text-text"
                          onClick={h.column.getToggleSortingHandler()}
                        >
                          <span className="truncate">{flexRender(h.column.columnDef.header, h.getContext())}</span>
                          {dir === 'asc' && <Icon as={ArrowUp} size={12} />}
                          {dir === 'desc' && <Icon as={ArrowDown} size={12} />}
                        </button>
                      ) : (
                        flexRender(h.column.columnDef.header, h.getContext())
                      )}
                    </th>
                  );
                })}
              </tr>
            ))}
          </thead>
        )}
        {!body && (
          <tbody>
            {padTop > 0 && (
              <tr aria-hidden>
                <td style={{ height: padTop }} colSpan={leafs.length} />
              </tr>
            )}
            {items.map((vi) => {
              const row = rows[vi.index];
              const isActive = row.id === activeId;
              const isSel = sel.has(row.id);
              const marker = isActive ? 'accent' : rowMarker?.(row.original);
              return (
                <tr
                  key={row.id}
                  ref={virt.measureElement}
                  data-index={vi.index}
                  id={`${domId}-r${vi.index}`}
                  role="row"
                  aria-selected={selectable ? isSel : isActive}
                  style={{ height: rowHeight }}
                  onClick={() => {
                    onActiveChange?.(row.id);
                    scrollRef.current?.focus({ preventScroll: true });
                  }}
                  onDoubleClick={() => onOpen?.(row.id)}
                  className={cx('cursor-default', isActive || isSel ? 'bg-selected' : 'hover:bg-selected', rowClassName?.(row.original))}
                >
                  {row.getVisibleCells().map((cell, ci) => {
                    const meta = cell.column.columnDef.meta;
                    const v = cell.getValue();
                    return (
                      <td
                        key={cell.id}
                        role="gridcell"
                        title={typeof v === 'string' || typeof v === 'number' ? String(v) : undefined}
                        className={cx(
                          'relative border-b border-border px-2',
                          meta?.wrap ? 'break-words whitespace-pre-line' : 'truncate',
                          alignTop && 'py-1.5 align-top',
                          meta?.align === 'right' && 'tnum text-right',
                          meta?.align === 'center' && 'text-center',
                          meta?.className,
                        )}
                      >
                        {ci === 0 && marker && (
                          <span aria-hidden className={cx('absolute inset-y-0 left-0 w-[3px]', marker === 'accent' ? 'bg-accent' : 'bg-warn')} />
                        )}
                        {cell.column.id === '__select' ? (
                          <span className="flex items-center justify-center" onClick={(e) => e.stopPropagation()}>
                            <Checkbox aria-label="Выбрать строку" isSelected={isSel} onChange={() => toggle(row.id)} />
                          </span>
                        ) : (
                          flexRender(cell.column.columnDef.cell, cell.getContext())
                        )}
                      </td>
                    );
                  })}
                </tr>
              );
            })}
            {padBottom > 0 && (
              <tr aria-hidden>
                <td style={{ height: padBottom }} colSpan={leafs.length} />
              </tr>
            )}
          </tbody>
        )}
      </table>
      {body}
    </div>
  );
}
