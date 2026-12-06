// «Пользователи»: таблица и карточка. Состояние в URL: выбранный пользователь, поиск, фильтры, создание, история.
// Выбранные для сброса паролей строки в URL не хранятся.
import { useMemo, useRef, useState } from 'react';
import { getRouteApi } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { createColumnHelper } from '@tanstack/react-table';
import { History, KeyRound, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { describeError, isApiError } from '@/api/errors';
import { useCatalog, useMe, usersQuery } from '@/api/queries/common';
import { useResetPasswords, useToggleUser, useUserHistory, type IssuedPassword } from '@/api/queries/users';
import type { UserResponse } from '@/api/types';
import { formatNumber, formatWage, plural } from '@/lib/format';
import { roleLabel } from '@/lib/labels';
import { Button, IconButton } from '@/ui/Button';
import { CatalogLayout } from '@/ui/CatalogLayout';
import { useConfirm } from '@/ui/ConfirmDialog';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, SearchInput } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { SaveIndicator, useSaveStatus, type SaveState } from '@/ui/save';
import { Deleted, RefName, Tag, WarnTag } from '@/ui/StatusBadge';
import { useToast } from '@/ui/Toast';
import { CreateForm } from './CreateForm';
import { EditForm } from './EditForm';
import { isReadOnlyUser, isTeacherRole } from './form';
import { ChangePasswordDialog, IssuedDialog } from './PasswordDialogs';

const route = getRouteApi('/users');
const col = createColumnHelper<UserResponse>();

function useColumns() {
  const departments = useCatalog('departments', true);
  return useMemo(() => {
    const byId = new Map(departments.data?.map((d) => [d.id, d]));
    return [
      col.accessor('name', {
        header: 'ФИО',
        cell: ({ row: { original: u } }) => (
          <span className="flex items-center gap-2">
            <span className="truncate">
              <Deleted deleted={!!u.deletedAt}>{u.name}</Deleted>
            </span>
            {u.deletedAt && <Tag tone="muted">удалён</Tag>}
          </span>
        ),
      }),
      col.accessor('login', { header: 'Логин', size: 150 }),
      col.accessor((u) => roleLabel[u.role], { id: 'role', header: 'Роль', size: 150 }),
      // значения accessor кэшируются в строке, поэтому имя кафедры берётся в cell: справочник может прийти позже
      col.display({
        id: 'department',
        header: 'Кафедра',
        size: 100,
        cell: ({ row: { original: u } }) => {
          if (!u.departmentId) return '—';
          const d = byId.get(u.departmentId);
          return d ? <RefName r={d} /> : '…';
        },
      }),
      col.accessor((u) => (u.wage === null ? '—' : formatWage(u.wage)), {
        id: 'wage',
        header: 'Ставка',
        size: 90,
        meta: { align: 'right' },
      }),
      col.accessor((u) => (u.hasPassword ? 'есть' : 'нет'), {
        id: 'password',
        header: 'Пароль',
        size: 80,
        meta: { headerTitle: 'Без пароля войти нельзя' },
        cell: ({ getValue }) => <span className={getValue() === 'нет' ? 'font-medium' : 'text-muted'}>{getValue()}</span>,
      }),
    ];
  }, [departments.data]);
}

/** «Не сохранено · Повторить» в карточке: SaveIndicator в одну строку и в 360px не помещается */
function SaveError({ state }: { state: SaveState }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-2">
      <WarnTag>Не сохранено</WarnTag>
      {/* отказы по логину и роли объяснены у самого поля */}
      {!isApiError(state.error, 'duplicateLogin') && !isApiError(state.error, 'teacherHasHours') && (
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

export function UsersPage() {
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  // один полный список: фильтры накладываются здесь, и карточка не пропадает вместе со строкой
  const all = useQuery(usersQuery({ showDeleted: true }));
  const q = search.q ?? '';
  const rows = useMemo(() => {
    const needle = q.trim().toLocaleLowerCase('ru');
    return all.data
      ?.filter(
        (u) =>
          (showDeleted || !u.deletedAt) &&
          (!search.teachers || isTeacherRole(u.role)) &&
          (!search.nopass || !u.hasPassword) &&
          `${u.name}\n${u.login}`.toLocaleLowerCase('ru').includes(needle),
      )
      .sort((a, b) => a.name.localeCompare(b.name, 'ru'));
  }, [all.data, q, showDeleted, search.teachers, search.nopass]);
  const columns = useColumns();
  const selected = search.new ? undefined : all.data?.find((u) => u.id === search.id);

  const [checked, setChecked] = useState<Set<string>>(new Set());
  // выбор относится только к видимым строкам: спрятанному фильтром пароль не сбросится
  const picked = useMemo(() => rows?.filter((u) => checked.has(u.id)) ?? [], [rows, checked]);
  const pickedIds = useMemo(() => new Set(picked.map((u) => u.id)), [picked]);

  const [issued, setIssued] = useState<IssuedPassword[] | null>(null);
  const [passwordFor, setPasswordFor] = useState<UserResponse | null>(null);

  const me = useMe();
  const toggle = useToggleUser();
  const reset = useResetPasswords();
  const confirm = useConfirm();
  const toast = useToast();
  const save = useSaveStatus();
  const history = useUserHistory(search.history && selected ? selected.id : null);
  const card = useRef<HTMLDivElement>(null);

  const set = (p: Partial<typeof search>) => void navigate({ search: (s) => ({ ...s, ...p }), replace: true });
  const open = (id: string | undefined) => {
    if (id !== search.id) save.reset();
    set({ id, new: undefined, history: id === search.id ? search.history : undefined });
  };

  const toggleUser = async (u: UserResponse) => {
    const restore = !!u.deletedAt;
    const verb = restore ? 'Восстановить' : 'Удалить';
    const ok = await confirm({
      title: `${verb} пользователя`,
      text: restore
        ? `Восстановить пользователя «${u.name}».`
        : `Удалить пользователя «${u.name}». Он не сможет войти, его часы останутся в записях. Восстановить можно здесь же: «Показать удалённые».`,
      action: verb,
    });
    if (ok) toggle.mutate(u, { onError: (e) => toast.error(e, restore ? 'Не восстановлен' : 'Не удалён') });
  };

  // удалённым, admin и «Системе» сервер временный пароль не выдаёт и отклоняет весь запрос
  const eligible = picked.filter((u) => !u.deletedAt && u.role !== 'admin' && !isReadOnlyUser(u));
  const resetPasswords = async () => {
    const skipped = picked.length - eligible.length;
    const n = eligible.length;
    const ok = await confirm({
      title: 'Сбросить пароли',
      text: (
        <>
          <p>
            Выдать временные пароли {formatNumber(n)} {plural(n, 'пользователю', 'пользователям', 'пользователям')}. Прежние
            пароли перестанут действовать.
          </p>
          <p className="mt-2 text-muted">
            {eligible.slice(0, 5).map((u) => u.name).join(', ')}
            {n > 5 && ` и ещё ${n - 5}`}
          </p>
          {skipped > 0 && <p className="mt-2">Пропущены удалённые и администраторы: {skipped}.</p>}
          {eligible.some((u) => u.id === me.data?.id) && <p className="mt-2">В списке вы сами: ваш пароль тоже сменится.</p>}
        </>
      ),
      action: 'Сбросить',
    });
    if (!ok) return;
    reset.mutate(
      eligible.map((u) => u.id),
      {
        onSuccess: (list) => {
          setIssued(list);
          setChecked(new Set());
        },
        onError: (e) => toast.error(e, 'Пароли не сброшены'),
      },
    );
  };

  const filtered = !!(q || search.teachers || search.nopass);

  return (
    <>
      <CatalogLayout
        title="Пользователи"
        meta={rows && <span className="tnum">{formatNumber(rows.length)}</span>}
        actions={
          <Button icon={<Icon as={Plus} />} onPress={() => set({ new: true, history: undefined })}>
            Создать
          </Button>
        }
        toolbar={
          <>
            <SearchInput className="w-56" placeholder="ФИО или логин" value={q} onChange={(v) => set({ q: v || undefined })} />
            <Checkbox isSelected={!!search.teachers} onChange={(v) => set({ teachers: v || undefined })}>
              Только преподаватели
            </Checkbox>
            <Checkbox isSelected={!!search.nopass} onChange={(v) => set({ nopass: v || undefined })}>
              Без пароля
            </Checkbox>
            <Checkbox isSelected={showDeleted} onChange={(v) => set({ deleted: v || undefined })}>
              Показать удалённые
            </Checkbox>
            {picked.length > 0 && (
              <div className="flex w-full items-center gap-2">
                <span className="tnum font-medium">Выбрано {picked.length}:</span>
                <Button
                  variant="primary"
                  icon={<Icon as={KeyRound} />}
                  isDisabled={!eligible.length || reset.isPending}
                  onPress={() => void resetPasswords()}
                >
                  Сбросить пароли
                </Button>
                <Button variant="quiet" onPress={() => setChecked(new Set())}>
                  Снять выбор
                </Button>
                {!eligible.length && <span className="text-muted">Удалённым и служебным пользователям пароль не выдаётся.</span>}
              </div>
            )}
          </>
        }
        table={
          // таблица монтируется только с данными: без них DataTable зацикливается на новом пустом массиве
          rows ? (
            <DataTable
              label="Пользователи"
              data={rows}
              columns={columns}
              getRowId={(u) => u.id}
              empty={filtered ? 'Никого не нашлось' : 'Пользователей пока нет'}
              activeId={selected?.id ?? null}
              onActiveChange={open}
              onOpen={() => card.current?.querySelector<HTMLElement>('input, button')?.focus()}
              onEscape={() => set({ id: undefined, new: undefined, history: undefined })}
              selectable
              selected={pickedIds}
              onSelectedChange={setChecked}
            />
          ) : all.error ? (
            <ErrorState error={all.error} onRetry={() => void all.refetch()} />
          ) : (
            <SkeletonRows />
          )
        }
        formTitle={search.new ? 'Новый пользователь' : selected ? <span title={selected.name}>{selected.name}</span> : undefined}
        formActions={
          selected && (
            <>
              {/* текст отказа длинный и в шапке не помещается: ошибка выводится в самой карточке */}
              {save.state.status !== 'error' && <SaveIndicator state={save.state} />}
              <IconButton label="История" onPress={() => set({ history: true })}>
                <Icon as={History} />
              </IconButton>
              {!isReadOnlyUser(selected) && (
                <IconButton label={selected.deletedAt ? 'Восстановить' : 'Удалить'} onPress={() => void toggleUser(selected)}>
                  <Icon as={selected.deletedAt ? RotateCcw : Trash2} />
                </IconButton>
              )}
            </>
          )
        }
        form={
          search.new ? (
            <CreateForm onCancel={() => set({ new: undefined })} onCreated={open} />
          ) : selected && isReadOnlyUser(selected) ? (
            <p className="text-muted">
              Служебный пользователь: автор операций, которые выполняет сама система. Его нельзя править, удалить или
              выдать ему пароль.
            </p>
          ) : selected ? (
            <div ref={card} className="flex flex-col gap-3">
              {save.state.status === 'error' && <SaveError state={save.state} />}
              <EditForm key={selected.id} user={selected} track={save.track} />
              <div className="flex items-center gap-3 border-t border-border pt-3">
                <Button icon={<Icon as={KeyRound} />} onPress={() => setPasswordFor(selected)}>
                  Сменить пароль
                </Button>
                <span className="text-sm text-muted">{selected.hasPassword ? 'Пароль задан' : 'Пароля нет, войти нельзя'}</span>
              </div>
            </div>
          ) : search.id && all.isLoading ? (
            <SkeletonRows rows={5} />
          ) : search.id && all.data ? (
            <EmptyState>Пользователь не найден.</EmptyState>
          ) : null
        }
      />
      <HistoryDrawer
        isOpen={!!search.history && !!selected}
        onClose={() => set({ history: undefined })}
        title={selected ? `История · ${selected.name}` : 'История'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
      <IssuedDialog
        list={issued}
        onClose={() => {
          setIssued(null);
          reset.reset();
        }}
      />
      {passwordFor && <ChangePasswordDialog user={passwordFor} onClose={() => setPasswordFor(null)} />}
    </>
  );
}
