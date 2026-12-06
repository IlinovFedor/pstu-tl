// Правая часть экрана «Дисциплины»: шапка дисциплины, быстрые выборы и массовые действия, таблица записей
// (удалённые — блоком внизу), панель активной записи и форма плана. «Показать удалённые» — в списке дисциплин.
import { forwardRef, useImperativeHandle, useMemo, useRef, useState } from 'react';
import { Plus } from 'lucide-react';
import { useDisciplineRecords } from '@/api/queries/disciplines';
import type { PlanHours, RecordType } from '@/api/types';
import { formatHours, formatNumber } from '@/lib/format';
import { cx } from '@/lib/cx';
import { recordTypeLabel, recordTypes, recordTypeShort } from '@/lib/labels';
import { BatchActions } from '@/features/records/BatchActions';
import { RecordPanel, type RecordPanelHandle } from '@/features/records/RecordPanel';
import { RecordPlanForm, type PlanFormState } from '@/features/records/RecordPlanForm';
import { RecordsTable } from '@/features/records/RecordsTable';
import { compareRecords, deletedLast, matchRecord, quickSelects } from '@/features/records/view';
import { Button } from '@/ui/Button';
import { ErrorState } from '@/ui/DataState';
import { SearchInput } from '@/ui/fields';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { Tag } from '@/ui/StatusBadge';

export type DisciplineDetailHandle = { focusTable: () => void };

export const DisciplineDetail = forwardRef<
  DisciplineDetailHandle,
  {
    yearId: string;
    disciplineId: string;
    /** и удалённые записи без распределения; удалённые с распределением видны всегда */
    showDeleted: boolean;
    recordId: string | undefined;
    onRecordChange: (id: string | undefined) => void;
    filter: string;
    onFilterChange: (q: string) => void;
    panelCollapsed: boolean;
    onTogglePanel: () => void;
    /** Новая запись создана в другой дисциплине */
    onGoToDiscipline: (disciplineId: string, recordId: string) => void;
    /** Esc в таблице без открытой записи и без выбора: к списку дисциплин */
    onLeave: () => void;
  }
>(function DisciplineDetail(
  { yearId, disciplineId, showDeleted, recordId, onRecordChange, filter, onFilterChange, panelCollapsed, onTogglePanel, onGoToDiscipline, onLeave },
  ref,
) {
  const q = useDisciplineRecords(yearId, disciplineId, showDeleted);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [planForm, setPlanForm] = useState<PlanFormState>(null);
  const tableWrap = useRef<HTMLDivElement>(null);
  const panelRef = useRef<RecordPanelHandle>(null);

  const focusTable = () => tableWrap.current?.querySelector<HTMLElement>('[role=grid]')?.focus();
  useImperativeHandle(ref, () => ({ focusTable }));

  const all = useMemo(
    () => (q.data ? [...q.data.records].sort((a, b) => deletedLast(a, b) || compareRecords(a, b)) : undefined),
    [q.data],
  );
  const rows = useMemo(() => all?.filter((r) => matchRecord(r, filter)), [all, filter]);
  const active = all?.find((r) => r.id === recordId);
  const selectedRecords = all?.filter((r) => selected.has(r.id)) ?? [];

  if (q.error && !q.data) {
    return (
      <Panel title="Дисциплина" className="flex-1">
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      </Panel>
    );
  }

  const d = q.data?.discipline;
  const plan = q.data ? sumHours(q.data.planHours) : 0;
  const dist = q.data ? sumHours(q.data.distributedHours) : 0;

  return (
    <Panel
      aria-label="Записи дисциплины"
      className="min-w-0 flex-1"
      bodyClassName="flex min-h-0 flex-1 flex-col"
      title={d ? <span className={cx(d.deletedAt && 'text-muted line-through')}>{d.name}</span> : '…'}
      meta={
        q.data && (
          <span className="flex items-center gap-3">
            <span className="tnum text-text">
              план {formatNumber(plan)} · распр. {formatNumber(dist)}
            </span>
            <TypePairs plan={q.data.planHours} dist={q.data.distributedHours} />
          </span>
        )
      }
      actions={
        <Button compact icon={<Icon as={Plus} />} onPress={() => setPlanForm({ mode: 'create', disciplineId })}>
          Запись
        </Button>
      }
      toolbar={
        <div className="flex w-full flex-col gap-2">
          <div className="flex items-center gap-2">
            <SearchInput
              hotkey={false}
              className="w-60"
              label="Фильтр записей"
              placeholder="Группа, вид, преподаватель"
              value={filter}
              onChange={onFilterChange}
            />
            <span className="ml-2 text-sm text-muted">Выбрать:</span>
            {quickSelects.map((s) => (
              <Button
                key={s.id}
                compact
                variant="quiet"
                aria-label={'title' in s ? `Выбрать: ${s.title}` : `Выбрать: ${s.label}`}
                onPress={() => setSelected(new Set((rows ?? []).filter(s.test).map((r) => r.id)))}
              >
                {s.label}
              </Button>
            ))}
          </div>
          {selectedRecords.length > 0 && (
            <BatchActions yearId={yearId} records={selectedRecords} onClear={() => setSelected(new Set())} />
          )}
        </div>
      }
    >
      <div ref={tableWrap} className="min-h-0 flex-1">
        <RecordsTable
          records={rows}
          isLoading={q.isLoading}
          error={q.error}
          onRetry={() => void q.refetch()}
          activeId={recordId ?? null}
          onActiveChange={onRecordChange}
          onOpen={() => panelRef.current?.focus()}
          onEscape={() => (recordId ? onRecordChange(undefined) : onLeave())}
          selected={selected}
          onSelectedChange={setSelected}
          empty={all?.length ? 'Нет записей по фильтру' : 'У дисциплины нет записей'}
          emptyAction={
            !all?.length && (
              <Button compact onPress={() => setPlanForm({ mode: 'create', disciplineId })}>
                Создать запись
              </Button>
            )
          }
        />
      </div>
      {active && (
        <RecordPanel
          key={active.id}
          ref={panelRef}
          yearId={yearId}
          record={active}
          collapsed={panelCollapsed}
          onToggleCollapsed={onTogglePanel}
          onClose={focusTable}
          onAssigned={focusTable}
          onEditPlan={() => setPlanForm({ mode: 'edit', record: active })}
        />
      )}
      <RecordPlanForm
        yearId={yearId}
        state={planForm}
        onClose={() => setPlanForm(null)}
        onCreated={(r) => (r.discipline.id === disciplineId ? onRecordChange(r.id) : onGoToDiscipline(r.discipline.id, r.id))}
      />
    </Panel>
  );
});

const sumHours = (h: PlanHours) => Object.values(h).reduce((s, x) => s + (x ?? 0), 0);

/** «Лек 36/36 Лаб 0/32 …»: несовпадающие пары — меткой warn */
function TypePairs({ plan, dist }: { plan: PlanHours; dist: PlanHours }) {
  const types = recordTypes.filter((t) => (plan[t] ?? 0) > 0 || (dist[t] ?? 0) > 0);
  return (
    <span className="flex min-w-0 items-center gap-2 overflow-hidden">
      {types.map((t: RecordType) => {
        const p = plan[t] ?? 0;
        const x = dist[t] ?? 0;
        const text = `${recordTypeShort[t]} ${formatNumber(x)}/${formatNumber(p)}`;
        const title = `${recordTypeLabel[t]}: распределено ${formatHours(x)} из ${formatHours(p)}`;
        return p === x ? (
          <span key={t} className="tnum shrink-0 text-sm" title={title}>
            {text}
          </span>
        ) : (
          <Tag key={t} tone="warn" title={title} className="tnum">
            {text}
          </Tag>
        );
      })}
    </span>
  );
}
