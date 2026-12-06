// «Годы»: список лет и карточка справа. Состояние в URL: выбранный год, поиск, удалённые, создание, история.
import { useMemo, useRef, useState, type FormEvent } from 'react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { createColumnHelper } from '@tanstack/react-table';
import { History, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { useYears } from '@/api/queries/common';
import { useCreateYear, useToggleYear, useYearHistory, type YearParams, type YearRequest } from '@/api/queries/year';
import type { YearResponse } from '@/api/types';
import { formatNumber, formatYearName } from '@/lib/format';
import { Button, IconButton } from '@/ui/Button';
import { CatalogLayout } from '@/ui/CatalogLayout';
import { useConfirm } from '@/ui/ConfirmDialog';
import { ErrorState, FormError, SkeletonRows } from '@/ui/DataState';
import { DataTable } from '@/ui/DataTable';
import { Checkbox, Field, NumberInput, SearchInput } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { SaveIndicator, useSaveStatus } from '@/ui/save';
import { Deleted, Tag } from '@/ui/StatusBadge';
import { useToast } from '@/ui/Toast';
import { ParamsFields } from './ParamsFields';
import { yearParams } from './view';

const route = getRouteApi('/years/');
const col = createColumnHelper<YearResponse>();

const columns = [
  col.accessor((y) => formatYearName(y.name), {
    id: 'name',
    header: 'Учебный год',
    cell: ({ row: { original: y }, getValue }) => (
      <span className="flex items-center gap-2">
        <Deleted deleted={!!y.deletedAt}>{getValue()}</Deleted>
        {y.deletedAt && <Tag tone="muted">удалён</Tag>}
      </span>
    ),
  }),
  ...yearParams.map((p) =>
    col.accessor((y) => formatNumber(y[p.key]), {
      id: p.key,
      header: p.short,
      size: 140,
      meta: { align: 'right', headerTitle: p.hint },
    }),
  ),
];

export function YearsPage() {
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const years = useYears(showDeleted);
  // карточка читает полный список: удалённый год остаётся открытым и после скрытия
  const all = useYears(true);
  const q = search.q ?? '';
  const rows = useMemo(
    () => years.data && [...years.data].sort((a, b) => b.name - a.name).filter((y) => formatYearName(y.name).includes(q.trim())),
    [years.data, q],
  );
  const selected = search.new ? undefined : all.data?.find((y) => y.id === search.id);

  const toggle = useToggleYear();
  const confirm = useConfirm();
  const toast = useToast();
  const history = useYearHistory(search.history && selected ? selected.id : null);
  const save = useSaveStatus();
  const card = useRef<HTMLDivElement>(null);

  const set = (p: Partial<typeof search>, replace = true) => void navigate({ search: (s) => ({ ...s, ...p }), replace });
  const select = (id: string) => {
    if (id !== search.id) save.reset();
    set({ id, new: undefined, history: search.history && id === search.id ? search.history : undefined });
  };

  const toggleYear = async (y: YearResponse) => {
    const restore = !!y.deletedAt;
    const name = formatYearName(y.name);
    const ok = await confirm({
      title: restore ? 'Восстановить год' : 'Удалить год',
      text: restore ? `Восстановить учебный год ${name}.` : `Удалить учебный год ${name}. Его можно будет восстановить здесь же.`,
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (ok) toggle.mutate(y, { onError: (e) => toast.error(e, restore ? 'Год не восстановлен' : 'Год не удалён') });
  };

  return (
    <>
      <CatalogLayout
        title="Годы"
        meta={years.data && <span className="tnum">{years.data.length}</span>}
        actions={
          <>
            <Checkbox isSelected={showDeleted} onChange={(v) => set({ deleted: v || undefined })}>
              Показать удалённые
            </Checkbox>
            <Button icon={<Icon as={Plus} />} onPress={() => set({ new: true, history: undefined })}>
              Год
            </Button>
          </>
        }
        toolbar={<SearchInput className="w-60" placeholder="Поиск года" value={q} onChange={(v) => set({ q: v || undefined })} />}
        table={
          rows ? (
            <DataTable
              label="Учебные годы"
              data={rows}
              columns={columns}
              getRowId={(y) => y.id}
              empty={years.data?.length ? 'Нет годов по поиску' : 'Годов пока нет'}
              activeId={selected?.id ?? null}
              onActiveChange={select}
              onOpen={() => card.current?.querySelector<HTMLElement>('input, a')?.focus()}
              onEscape={() => set({ id: undefined, new: undefined })}
            />
          ) : years.error ? (
            <ErrorState error={years.error} onRetry={() => void years.refetch()} />
          ) : (
            <SkeletonRows />
          )
        }
        formTitle={search.new ? 'Новый год' : selected ? formatYearName(selected.name) : undefined}
        formActions={
          selected && (
            <>
              <SaveIndicator state={save.state} />
              <IconButton label="История" onPress={() => set({ history: true })}>
                <Icon as={History} />
              </IconButton>
              <IconButton label={selected.deletedAt ? 'Восстановить' : 'Удалить'} onPress={() => void toggleYear(selected)}>
                <Icon as={selected.deletedAt ? RotateCcw : Trash2} />
              </IconButton>
            </>
          )
        }
        form={
          search.new ? (
            all.data ? (
              <CreateForm
                years={all.data}
                onCancel={() => set({ new: undefined })}
                onCreated={(id) => set({ id, new: undefined })}
              />
            ) : (
              <SkeletonRows rows={5} />
            )
          ) : selected ? (
            <div ref={card} className="flex flex-col gap-3">
              {selected.deletedAt && <div className="text-muted">Год удалён.</div>}
              <div className="text-sm text-muted">Номер года после создания не меняется.</div>
              <ParamsFields key={selected.id} year={selected} track={save.track} />
              {!selected.deletedAt && (
                <div className="flex gap-4 border-t border-border pt-2">
                  <Link
                    to="/years/$yearId/disciplines/{-$disciplineId}"
                    params={{ yearId: selected.id }}
                    className="text-accent hover:text-hover"
                  >
                    Открыть год
                  </Link>
                  <Link to="/years/$yearId/settings" params={{ yearId: selected.id }} className="text-accent hover:text-hover">
                    Автоматизации
                  </Link>
                </div>
              )}
            </div>
          ) : null
        }
      />
      <HistoryDrawer
        isOpen={!!search.history && !!selected}
        onClose={() => set({ history: undefined })}
        title={selected ? `История · ${formatYearName(selected.name)}` : 'История'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </>
  );
}

type Draft = { [K in keyof YearRequest]: number | null };

/** Форма создания. Параметры подставлены из самого позднего живого года */
function CreateForm({
  years,
  onCancel,
  onCreated,
}: {
  years: YearResponse[];
  onCancel: () => void;
  onCreated: (id: string) => void;
}) {
  const create = useCreateYear();
  const [draft, setDraft] = useState<Draft>(() => {
    const last = years.filter((y) => !y.deletedAt).sort((a, b) => b.name - a.name)[0];
    const param = (k: keyof YearParams) => last?.[k] ?? null;
    return {
      name: last ? last.name + 1 : null,
      wageNormalHours: param('wageNormalHours'),
      extHourlyWageTier1: param('extHourlyWageTier1'),
      extHourlyWageTier2: param('extHourlyWageTier2'),
      extHourlyWageTier3: param('extHourlyWageTier3'),
      wageTolerance: param('wageTolerance'),
    };
  });
  const [touched, setTouched] = useState(false);
  const bad = (k: keyof Draft) => draft[k] === null || !Number.isInteger(draft[k]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if ((Object.keys(draft) as (keyof Draft)[]).some(bad)) return;
    create.mutate(draft as YearRequest, { onSuccess: (y) => onCreated(y.id) });
  };

  const field = (k: keyof Draft, label: string, hint: string, autoFocus?: boolean) => (
    <Field key={k} label={label} hint={hint} error={touched && bad(k) ? 'Нужно целое число' : undefined}>
      <NumberInput
        aria-label={label}
        className="w-32"
        autoFocus={autoFocus}
        value={draft[k]}
        onChange={(v) => setDraft((d) => ({ ...d, [k]: v }))}
        invalid={touched && bad(k)}
      />
    </Field>
  );

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => e.key === 'Escape' && onCancel()}
      className="flex flex-col gap-3"
    >
      <FormError error={create.error} />
      {field('name', 'Год начала', 'Например, 2026 — учебный год 2026/27', true)}
      {yearParams.map((p) => field(p.key, p.label, p.hint))}
      <div className="flex gap-2">
        <Button type="submit" variant="primary" isDisabled={create.isPending}>
          Создать
        </Button>
        <Button onPress={onCancel}>Отмена</Button>
      </div>
    </form>
  );
}
