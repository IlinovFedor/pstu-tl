// Сравнение с другим годом: таблица «дисциплина в семестре», снизу записи выбранной строки за оба года.
// Состояние в URL: второй год, поиск, статус, открытая строка.
import { useMemo, useRef } from 'react';
import { getRouteApi } from '@tanstack/react-router';
import { createColumnHelper } from '@tanstack/react-table';
import { useYears } from '@/api/queries/common';
import { useDiffs } from '@/api/queries/year';
import { cx } from '@/lib/cx';
import { formatNumber, formatSigned, formatYearName } from '@/lib/format';
import { Button } from '@/ui/Button';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { DataTable } from '@/ui/DataTable';
import { SearchInput, Select } from '@/ui/fields';
import { Panel } from '@/ui/Panel';
import { DiffRecords } from './DiffRecords';
import { diffStatuses, diffStatusLabel, DiffStatusTag, rowId, type DiffRow, type DiffStatus } from './diffView';
import { otherYears, previousYear } from './view';

const route = getRouteApi('/years/$yearId/diff');
const col = createColumnHelper<DiffRow>();

/** Преподаватель на строку */
const teacherNames = (list: DiffRow['currentTeachers']) => list.map((t) => t.name).join('\n') || '—';

function diffColumns(cur: string, target: string) {
  return [
    col.accessor((r) => r.discipline.name, { id: 'discipline', header: 'Дисциплина', meta: { wrap: true } }),
    col.accessor('term', { header: 'Сем', size: 48, meta: { align: 'right' } }),
    col.accessor('status', { header: 'Статус', size: 136, cell: (c) => <DiffStatusTag status={c.getValue()} /> }),
    col.accessor((r) => formatNumber(r.currentHours), { id: 'cur', header: `Ч ${cur}`, size: 88, meta: { align: 'right' } }),
    col.accessor((r) => formatNumber(r.targetHours), { id: 'target', header: `Ч ${target}`, size: 88, meta: { align: 'right' } }),
    col.accessor((r) => formatSigned(r.currentHours - r.targetHours), {
      id: 'delta',
      header: 'Разница',
      size: 80,
      meta: { align: 'right', headerTitle: `Часы ${cur} минус часы ${target}` },
    }),
    col.accessor((r) => teacherNames(r.currentTeachers), { id: 'curT', header: `Преподаватели ${cur}`, size: 224, meta: { wrap: true } }),
    col.accessor((r) => teacherNames(r.targetTeachers), { id: 'targetT', header: `Преподаватели ${target}`, size: 224, meta: { wrap: true } }),
  ];
}

export function DiffPage() {
  const { yearId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const years = useYears(true);
  const wrap = useRef<HTMLDivElement>(null);

  const current = years.data?.find((y) => y.id === yearId);
  const others = otherYears(years.data ?? [], yearId);
  const targetId = search.target ?? previousYear(years.data ?? [], yearId);
  const target = years.data?.find((y) => y.id === targetId);
  const diff = useDiffs(yearId, targetId);
  const data = diff.data;

  const q = search.q ?? '';
  const status = search.status;
  const found = useMemo(() => {
    const s = q.trim().toLowerCase();
    return data?.rows
      .filter((r) => !s || r.discipline.name.toLowerCase().includes(s))
      .sort((a, b) => a.discipline.name.localeCompare(b.discipline.name, 'ru') || a.term - b.term);
  }, [data, q]);
  const rows = useMemo(() => found?.filter((r) => !status || r.status === status), [found, status]);
  const open = rows?.find((r) => rowId(r) === search.row);

  const curName = current ? formatYearName(current.name) : '';
  const targetName = target ? formatYearName(target.name) : '';
  const columns = useMemo(() => diffColumns(curName, targetName), [curName, targetName]);

  const set = (p: Partial<typeof search>) => void navigate({ search: (s) => ({ ...s, ...p }), replace: true });
  const count = (s?: DiffStatus) => found?.filter((r) => !s || r.status === s).length ?? 0;
  const focusTable = () => wrap.current?.querySelector<HTMLElement>('[role=grid]')?.focus({ preventScroll: true });
  const close = () => {
    set({ row: undefined });
    focusTable();
  };

  let body;
  if (years.error && !years.data) body = <ErrorState error={years.error} onRetry={() => void years.refetch()} />;
  else if (years.data && !targetId)
    body = <EmptyState>{others.length ? 'Выберите год для сравнения.' : 'Сравнивать не с чем: других годов нет.'}</EmptyState>;
  else if (diff.error && !data) body = <ErrorState error={diff.error} onRetry={() => void diff.refetch()} />;
  else if (!rows) body = <SkeletonRows rows={12} />;
  else
    body = (
      <DataTable
        label="Сравнение лет"
        data={rows}
        columns={columns}
        getRowId={rowId}
        alignTop
        empty={data?.rows.length ? 'Нет строк по фильтру' : 'В обоих годах нет записей'}
        activeId={open ? rowId(open) : null}
        onActiveChange={(row) => set({ row })}
        onOpen={(row) => set({ row })}
        onEscape={() => set({ row: undefined })}
      />
    );

  return (
    <div className="flex h-full min-h-0 flex-col">
      <Panel
        aria-label="Сравнение с другим годом"
        title={`Сравнение ${curName}`}
        className="flex-1"
        bodyClassName="min-h-0 flex-1"
        actions={
          <>
            <span className="text-sm text-muted">с годом</span>
            <Select
              label="Год для сравнения"
              className="w-32"
              value={target && target.id !== yearId ? target.id : null}
              onChange={(v) => set({ target: v, row: undefined })}
              isDisabled={!others.length}
              options={others.map((y) => ({ id: y.id, label: formatYearName(y.name) }))}
            />
          </>
        }
        toolbar={
          <>
            <SearchInput className="w-60" placeholder="Поиск дисциплины" value={q} onChange={(v) => set({ q: v || undefined })} />
            <div role="group" aria-label="Фильтр по статусу" className="flex gap-1">
              {[undefined, ...diffStatuses].map((s) => (
                <Button
                  key={s ?? 'all'}
                  compact
                  variant={status === s ? 'secondary' : 'quiet'}
                  aria-pressed={status === s}
                  className={cx(status === s && 'bg-selected font-medium')}
                  onPress={() => set({ status: s })}
                >
                  {s ? diffStatusLabel[s] : 'все'} <span className="tnum">{count(s)}</span>
                </Button>
              ))}
            </div>
          </>
        }
      >
        <div ref={wrap} className="h-full min-h-0">
          {body}
        </div>
      </Panel>
      {open && targetId && <DiffRecords yearId={yearId} targetYearId={targetId} row={open} onClose={close} />}
    </div>
  );
}
