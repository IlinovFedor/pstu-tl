// «Справочники»: список справочников, таблица и карточка. Состояние в URL: справочник и объект в path,
// поиск, удалённые, создание и история — в search.
import { useMemo, useRef } from 'react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { History, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { useCatalogHistory, useToggleCatalog, type CatalogEntity } from '@/api/queries/catalog';
import { useCatalog } from '@/api/queries/common';
import type { CatalogKind } from '@/api/queries/keys';
import { cx } from '@/lib/cx';
import { formatNumber } from '@/lib/format';
import { Button, IconButton } from '@/ui/Button';
import { CatalogLayout } from '@/ui/CatalogLayout';
import { useConfirm } from '@/ui/ConfirmDialog';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, SearchInput } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { SaveIndicator, useSaveStatus } from '@/ui/save';
import { useToast } from '@/ui/Toast';
import { useColumns } from './columns';
import { CreateForm } from './CreateForm';
import { EditForm } from './EditForm';
import { entityName, kinds, specs } from './spec';

const route = getRouteApi('/catalog/$kind/{-$id}');

export function CatalogPage({ kind }: { kind: CatalogKind }) {
  const spec = specs[kind];
  const { id } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const list = useCatalog(kind, showDeleted);
  // карточка читает полный список: удалённый объект остаётся открытым и после скрытия
  const all = useCatalog(kind, true);
  const q = search.q ?? '';
  const rows = useMemo<CatalogEntity[] | undefined>(() => {
    const needle = q.trim().toLocaleLowerCase('ru');
    return list.data
      ?.filter((x) => entityName(x).toLocaleLowerCase('ru').includes(needle))
      .sort((a, b) => entityName(a).localeCompare(entityName(b), 'ru', { numeric: true }));
  }, [list.data, q]);
  const columns = useColumns(kind);
  const selected: CatalogEntity | undefined = search.new ? undefined : all.data?.find((x) => x.id === id);

  const toggle = useToggleCatalog(kind);
  const confirm = useConfirm();
  const toast = useToast();
  const save = useSaveStatus();
  const history = useCatalogHistory(kind, search.history && selected ? selected.id : null);
  const card = useRef<HTMLDivElement>(null);

  const setSearch = (p: Partial<typeof search>) => void navigate({ search: (s) => ({ ...s, ...p }), replace: true });
  const open = (nextId: string | undefined) => {
    if (nextId !== id) save.reset();
    void navigate({
      params: { kind, id: nextId },
      search: (s) => ({ q: s.q, deleted: s.deleted, history: nextId === id ? s.history : undefined }),
      replace: true,
    });
  };

  const toggleItem = async (x: CatalogEntity) => {
    const restore = !!x.deletedAt;
    const verb = restore ? 'Восстановить' : 'Удалить';
    const ok = await confirm({
      title: `${verb} ${spec.accusative}`,
      text: `${verb} ${spec.accusative} «${entityName(x)}».${restore ? '' : ' Восстановить можно здесь же: «Показать удалённые».'}`,
      action: verb,
    });
    if (ok) toggle.mutate(x, { onError: (e) => toast.error(e, restore ? 'Не восстановлено' : 'Не удалено') });
  };

  return (
    <>
      <CatalogLayout
        aside={
          <Panel title="Справочники" className="flex-1">
            <nav aria-label="Справочники">
              {kinds.map((k) => (
                <Link
                  key={k}
                  to="/catalog/$kind/{-$id}"
                  params={{ kind: k, id: undefined }}
                  search={{ deleted: search.deleted }}
                  onClick={() => save.reset()}
                  aria-current={k === kind ? 'page' : undefined}
                  className={cx(
                    'flex h-8 items-center border-l-3 px-3 hover:bg-hover hover:text-on-hover',
                    k === kind ? 'border-accent bg-selected font-medium' : 'border-transparent',
                  )}
                >
                  {specs[k].title}
                </Link>
              ))}
            </nav>
          </Panel>
        }
        title={spec.title}
        meta={rows && <span className="tnum">{formatNumber(rows.length)}</span>}
        actions={
          <>
            <Checkbox isSelected={showDeleted} onChange={(v) => setSearch({ deleted: v || undefined })}>
              Показать удалённые
            </Checkbox>
            <Button icon={<Icon as={Plus} />} onPress={() => setSearch({ new: true, history: undefined })}>
              Создать
            </Button>
          </>
        }
        toolbar={<SearchInput className="w-72" value={q} onChange={(v) => setSearch({ q: v || undefined })} />}
        table={
          // таблица монтируется только с данными: без них DataTable зацикливается на новом пустом массиве
          rows ? (
            <DataTable
              label={spec.title}
              data={rows}
              columns={columns}
              getRowId={(x) => x.id}
              empty={list.data?.length ? 'Ничего не найдено' : 'Здесь пока пусто'}
              activeId={selected?.id ?? null}
              onActiveChange={open}
              onOpen={() => card.current?.querySelector<HTMLElement>('input, button')?.focus()}
              onEscape={() => open(undefined)}
            />
          ) : list.error ? (
            <ErrorState error={list.error} onRetry={() => void list.refetch()} />
          ) : (
            <SkeletonRows />
          )
        }
        formTitle={search.new ? spec.newTitle : selected ? <span title={entityName(selected)}>{entityName(selected)}</span> : undefined}
        formActions={
          selected && (
            <>
              <SaveIndicator state={save.state} />
              <IconButton label="История" onPress={() => setSearch({ history: true })}>
                <Icon as={History} />
              </IconButton>
              <IconButton label={selected.deletedAt ? 'Восстановить' : 'Удалить'} onPress={() => void toggleItem(selected)}>
                <Icon as={selected.deletedAt ? RotateCcw : Trash2} />
              </IconButton>
            </>
          )
        }
        form={
          search.new ? (
            <CreateForm key={kind} kind={kind} onCancel={() => setSearch({ new: undefined })} onCreated={open} />
          ) : selected ? (
            <div ref={card}>
              <EditForm key={selected.id} kind={kind} item={selected} track={save.track} />
            </div>
          ) : id && all.isLoading ? (
            <SkeletonRows rows={5} />
          ) : id && all.error ? (
            <ErrorState error={all.error} onRetry={() => void all.refetch()} />
          ) : id ? (
            <EmptyState>Объект не найден.</EmptyState>
          ) : null
        }
      />
      <HistoryDrawer
        isOpen={!!search.history && !!selected}
        onClose={() => setSearch({ history: undefined })}
        title={selected ? `История · ${entityName(selected)}` : 'История'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </>
  );
}
