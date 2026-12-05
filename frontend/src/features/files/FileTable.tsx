// Список файлов одной секции: DataTable без шапки, в строке — название, подпись и действия.
// Стрелки двигают строку, Enter — основное действие; кнопки действий доступны Tab.
import { useMemo, useState } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import { Download, History, RotateCcw, Trash2 } from 'lucide-react';
import { cx } from '@/lib/cx';
import { IconButton } from '@/ui/Button';
import { DataTable } from '@/ui/DataTable';
import { ErrorState, SkeletonRows } from '@/ui/DataState';
import { Icon } from '@/ui/Icon';

export type FileRow = {
  id: string;
  title: string;
  subtitle: string;
  deleted: boolean;
  onDownload: () => void;
  onToggle: () => void;
  onHistory?: () => void;
};

const col = createColumnHelper<FileRow>();

const columns = [
  col.display({
    id: 'file',
    cell: ({ row: { original: f } }) => (
      <div className="flex min-w-0 flex-col py-0.5" title={`${f.title}\n${f.subtitle}`}>
        <span className={cx('truncate', f.deleted && 'text-muted line-through')}>{f.title}</span>
        <span className="tnum truncate text-sm text-muted">
          {f.deleted && 'удалён · '}
          {f.subtitle}
        </span>
      </div>
    ),
  }),
  col.display({
    id: 'actions',
    size: 104,
    cell: ({ row: { original: f } }) => (
      // клик по кнопке не должен переводить фокус в таблицу
      <div className="flex justify-end" onClick={(e) => e.stopPropagation()} onDoubleClick={(e) => e.stopPropagation()}>
        <IconButton compact label={`Скачать: ${f.title}`} onPress={f.onDownload}>
          <Icon as={Download} />
        </IconButton>
        {f.onHistory && (
          <IconButton compact label={`История: ${f.title}`} onPress={f.onHistory}>
            <Icon as={History} />
          </IconButton>
        )}
        <IconButton compact label={`${f.deleted ? 'Восстановить' : 'Удалить'}: ${f.title}`} onPress={f.onToggle}>
          <Icon as={f.deleted ? RotateCcw : Trash2} />
        </IconButton>
      </div>
    ),
  }),
];

export function FileTable({
  label,
  rows,
  isLoading,
  error,
  onRetry,
  empty,
}: {
  label: string;
  rows: FileRow[] | undefined;
  isLoading: boolean;
  error: unknown;
  onRetry: () => void;
  empty: string;
}) {
  const [activeId, setActiveId] = useState<string | null>(null);
  const byId = useMemo(() => new Map(rows?.map((r) => [r.id, r])), [rows]);
  // DataTable без data зацикливает рендер (новый [] на каждый проход), поэтому монтируем его только с данными
  if (!rows) return error && !isLoading ? <ErrorState error={error} onRetry={onRetry} /> : <SkeletonRows rows={4} height={44} />;
  return (
    <DataTable
      label={label}
      data={rows}
      columns={columns}
      getRowId={(f) => f.id}
      empty={empty}
      hideHeader
      rowHeight={44}
      activeId={activeId}
      onActiveChange={setActiveId}
      onOpen={(id) => {
        const f = byId.get(id);
        if (f) (f.onHistory ?? f.onDownload)();
      }}
    />
  );
}
