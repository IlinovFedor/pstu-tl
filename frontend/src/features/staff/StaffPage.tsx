// «Состав года»: люди года с должностью и ставкой этого года. Таблица и карточка; состояние в URL:
// выбранный человек (id пользователя), поиск, «Показать удалённые», форма добавления, история.
import { useMemo, useRef } from 'react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { createColumnHelper } from '@tanstack/react-table';
import { History, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { describeError, isApiError } from '@/api/errors';
import { useYears } from '@/api/queries/common';
import { useToggleYearTeacher, useYearStaff, useYearTeacherHistory } from '@/api/queries/staff';
import { useYearTeachers } from '@/api/queries/teachers';
import type { YearTeacher } from '@/api/types';
import { goneLabel, totalHours } from '@/features/teachers/view';
import { formatHours, formatNumber, formatWage, formatYearName } from '@/lib/format';
import { isTeacherJob, jobLabel, recordIssueShort } from '@/lib/labels';
import { Button, IconButton } from '@/ui/Button';
import { CatalogLayout } from '@/ui/CatalogLayout';
import { useConfirm } from '@/ui/ConfirmDialog';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, SearchInput } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { SaveIndicator, useSaveStatus, type SaveState } from '@/ui/save';
import { Deleted, Tag, WarnTag } from '@/ui/StatusBadge';
import { useToast } from '@/ui/Toast';
import { CreateForm } from './CreateForm';
import { EditForm } from './EditForm';

const route = getRouteApi('/years/$yearId/staff');
const col = createColumnHelper<YearTeacher>();

function useColumns(hours: Map<string, number> | undefined) {
  return useMemo(
    () => [
      col.accessor((t) => t.user.name, {
        id: 'name',
        header: 'ФИО',
        cell: ({ row: { original: t } }) => {
          const gone = goneLabel(t);
          return (
            <span className="flex items-center gap-2">
              <span className="truncate">
                <Deleted deleted={!!gone}>{t.user.name}</Deleted>
              </span>
              {gone && (
                <Tag tone="muted" title={gone.title}>
                  {gone.label}
                </Tag>
              )}
            </span>
          );
        },
      }),
      col.accessor((t) => jobLabel[t.job], { id: 'job', header: 'Должность', size: 160 }),
      col.accessor((t) => t.wage, {
        id: 'wage',
        header: 'Ставка',
        size: 90,
        meta: { align: 'right', headerTitle: 'Доля ставки в этом году' },
        cell: ({ getValue }) => {
          const v = getValue();
          return v === null ? <span className="text-muted">—</span> : formatWage(v);
        },
      }),
      // часы берутся из ведомости, она может прийти позже списка: поэтому в cell
      col.display({
        id: 'hours',
        header: 'Часы',
        size: 90,
        meta: { align: 'right', headerTitle: 'Часы в живых записях года' },
        cell: ({ row: { original: t } }) => {
          if (!isTeacherJob(t.job)) return <span className="text-muted">—</span>;
          if (!hours) return <span className="text-muted">…</span>;
          const h = hours.get(t.userId) ?? 0;
          return h ? (
            <Link
              to="/years/$yearId/teachers/$teacherId"
              params={{ yearId: t.yearId, teacherId: t.userId }}
              tabIndex={-1}
              className="text-accent hover:text-hover"
            >
              {formatHours(h)}
            </Link>
          ) : (
            <span className="text-muted">{formatHours(0)}</span>
          );
        },
      }),
    ],
    [hours],
  );
}

/** «Не сохранено · Повторить» в карточке: в шапку 360px текст отказа не помещается */
function SaveError({ state }: { state: SaveState }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-2">
      <WarnTag>Не сохранено</WarnTag>
      {/* отказ из-за часов объяснён у поля должности */}
      {!isApiError(state.error, 'teacherHasHours') && (
        <span title={describeError(state.error).detail ?? undefined}>{describeError(state.error).text}</span>
      )}
      {state.retry && (
        <Button compact onPress={state.retry}>
          Повторить
        </Button>
      )}
    </div>
  );
}

export function StaffPage() {
  const { yearId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const staff = useYearStaff(yearId);
  const sheet = useYearTeachers(yearId);
  const years = useYears(true);
  const year = years.data?.find((y) => y.id === yearId);

  const hours = useMemo(
    () => sheet.data && new Map(sheet.data.summaryTeachers.map((t) => [t.userId, totalHours(t)])),
    [sheet.data],
  );
  const columns = useColumns(hours);

  const q = search.q ?? '';
  // один полный список: фильтры накладываются здесь, и карточка не пропадает вместе со строкой
  const rows = useMemo(() => {
    const needle = q.trim().toLocaleLowerCase('ru');
    return staff.data
      ?.filter((t) => (showDeleted || !t.deletedAt) && t.user.name.toLocaleLowerCase('ru').includes(needle))
      .sort((a, b) => a.user.name.localeCompare(b.user.name, 'ru'));
  }, [staff.data, q, showDeleted]);
  const deletedCount = staff.data?.filter((t) => t.deletedAt).length ?? 0;
  const selected = search.new ? undefined : staff.data?.find((t) => t.userId === search.id);

  const toggle = useToggleYearTeacher(yearId);
  const confirm = useConfirm();
  const toast = useToast();
  const save = useSaveStatus();
  const history = useYearTeacherHistory(yearId, search.history && selected ? selected.userId : null);
  const card = useRef<HTMLDivElement>(null);

  const set = (p: Partial<typeof search>) => void navigate({ search: (s) => ({ ...s, ...p }), replace: true });
  const open = (id: string | undefined) => {
    if (id !== search.id) save.reset();
    set({ id, new: undefined, history: id === search.id ? search.history : undefined });
  };

  const yearName = year ? formatYearName(year.name) : '';

  const toggleRow = async (t: YearTeacher) => {
    const restore = !!t.deletedAt;
    const h = hours?.get(t.userId) ?? 0;
    const ok = await confirm({
      title: restore ? 'Восстановить в составе года' : 'Удалить из состава года',
      text: restore ? (
        `Восстановить «${t.user.name}» в составе года ${yearName}: ${jobLabel[t.job].toLowerCase()}${t.wage !== null ? `, ${formatWage(t.wage)}` : ''}.`
      ) : (
        <>
          <p>Удалить «{t.user.name}» из состава года {yearName}. Новые часы ему назначить будет нельзя.</p>
          {h > 0 && (
            <p className="mt-2">
              У него {formatHours(h)} в записях года: назначения останутся и будут считаться в нагрузке, а записи получат
              ошибку «{recordIssueShort.deletedYearTeacher}», пока назначения не снимут.
            </p>
          )}
          <p className="mt-2 text-muted">Восстановить можно здесь же: «Показать удалённые».</p>
        </>
      ),
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (!ok) return;
    toggle.mutate(t, {
      onSuccess: () => {
        // удалённый остаётся выбранным: показываем удалённых, чтобы строка не пропала
        if (!restore) set({ id: t.userId, new: undefined, deleted: true });
        else open(t.userId);
      },
      onError: (e) => toast.error(e, restore ? 'Не восстановлен в составе' : 'Не удалён из состава'),
    });
  };

  const filtered = !!q;

  return (
    <>
      <CatalogLayout
        title={`Состав года ${yearName}`}
        meta={rows && <span className="tnum">{formatNumber(rows.length)}</span>}
        actions={
          <Button icon={<Icon as={Plus} />} onPress={() => set({ new: true, history: undefined })}>
            Добавить
          </Button>
        }
        toolbar={
          <>
            <SearchInput className="w-56" placeholder="ФИО" value={q} onChange={(v) => set({ q: v || undefined })} />
            <Checkbox isSelected={showDeleted} onChange={(v) => set({ deleted: v || undefined })}>
              Показать удалённые <span className="tnum text-muted">{deletedCount}</span>
            </Checkbox>
            <span className="ml-auto text-sm text-muted">Должность и ставка — этого года; часы назначаются только преподавателям</span>
          </>
        }
        table={
          // таблица монтируется только с данными: без них DataTable зацикливается на новом пустом массиве
          rows ? (
            <DataTable
              label="Состав года"
              data={rows}
              columns={columns}
              getRowId={(t) => t.userId}
              empty={filtered ? 'Никого не нашлось' : 'В составе года пока никого нет'}
              emptyAction={
                !filtered && (
                  <Button compact onPress={() => set({ new: true })}>
                    Добавить
                  </Button>
                )
              }
              activeId={selected?.userId ?? null}
              onActiveChange={open}
              onOpen={() => card.current?.querySelector<HTMLElement>('input, button')?.focus()}
              onEscape={() => set({ id: undefined, new: undefined, history: undefined })}
              rowClassName={(t) => (goneLabel(t) ? 'text-muted' : undefined)}
            />
          ) : staff.error ? (
            <ErrorState error={staff.error} onRetry={() => void staff.refetch()} />
          ) : (
            <SkeletonRows />
          )
        }
        formTitle={search.new ? 'Добавить в состав' : selected ? <span title={selected.user.name}>{selected.user.name}</span> : undefined}
        formActions={
          selected && (
            <>
              {save.state.status !== 'error' && <SaveIndicator state={save.state} />}
              <IconButton label="История" onPress={() => set({ history: true })}>
                <Icon as={History} />
              </IconButton>
              <IconButton
                label={selected.deletedAt ? 'Восстановить в составе' : 'Удалить из состава'}
                isDisabled={toggle.isPending}
                onPress={() => void toggleRow(selected)}
              >
                <Icon as={selected.deletedAt ? RotateCcw : Trash2} />
              </IconButton>
            </>
          )
        }
        form={
          search.new ? (
            staff.data ? (
              <CreateForm
                yearId={yearId}
                staff={staff.data}
                onCancel={() => set({ new: undefined })}
                onCreated={open}
                onRestore={(t) => void toggleRow(t)}
              />
            ) : (
              <SkeletonRows rows={4} />
            )
          ) : selected ? (
            <div ref={card} className="flex flex-col gap-3">
              {save.state.status === 'error' && <SaveError state={save.state} />}
              <EditForm key={selected.userId} yearId={yearId} row={selected} track={save.track} />
              {isTeacherJob(selected.job) && (
                <div className="border-t border-border pt-3">
                  <Link
                    to="/years/$yearId/teachers/$teacherId"
                    params={{ yearId, teacherId: selected.userId }}
                    className="text-accent hover:text-hover"
                  >
                    Записи и калькуляция преподавателя
                  </Link>
                </div>
              )}
            </div>
          ) : search.id && staff.isLoading ? (
            <SkeletonRows rows={4} />
          ) : search.id && staff.data ? (
            <EmptyState>Этого человека нет в составе года.</EmptyState>
          ) : null
        }
      />
      <HistoryDrawer
        isOpen={!!search.history && !!selected}
        onClose={() => set({ history: undefined })}
        title={selected ? `История · ${selected.user.name} · ${yearName}` : 'История'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </>
  );
}
