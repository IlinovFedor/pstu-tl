// Тело экрана преподавателя: калькуляция, быстрые выборы и массовые действия, таблица записей, панель записи.
import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { S, RecordResponse, YearTeacher } from '@/api/types';
import { BatchActions } from '@/features/records/BatchActions';
import { RecordPanel, type RecordPanelHandle } from '@/features/records/RecordPanel';
import { RecordPlanForm, type PlanFormState } from '@/features/records/RecordPlanForm';
import { RecordsTable } from '@/features/records/RecordsTable';
import { compareRecords, deletedLast, matchRecord, quickSelects } from '@/features/records/view';
import { Button } from '@/ui/Button';
import { SearchInput } from '@/ui/fields';
import { CalcTable } from './CalcTable';

export function TeacherRecords({
  yearId,
  data,
  tolerance,
  recordId,
  onRecordChange,
  filter,
  onFilterChange,
  onLeave,
  toolbarSlot,
}: {
  yearId: string;
  data: { teacher: YearTeacher; calculations: S<'Calculations'>; records: RecordResponse[] };
  tolerance: number | undefined;
  recordId: string | undefined;
  onRecordChange: (id: string | undefined) => void;
  filter: string;
  onFilterChange: (q: string) => void;
  /** Esc в таблице без выбора и панели — назад к ведомости */
  onLeave: () => void;
  /** Место в шапке экрана под поиск и быстрые выборы */
  toolbarSlot: HTMLElement | null;
}) {
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [planForm, setPlanForm] = useState<PlanFormState>(null);
  const [panelCollapsed, setPanelCollapsed] = useState(false);
  const tableWrap = useRef<HTMLDivElement>(null);
  const panelRef = useRef<RecordPanelHandle>(null);

  const focusTable = () => tableWrap.current?.querySelector<HTMLElement>('[role=grid]')?.focus();
  useEffect(focusTable, []);

  const all = useMemo(
    () =>
      [...data.records].sort(
        (a, b) => deletedLast(a, b) || a.discipline.name.localeCompare(b.discipline.name, 'ru') || compareRecords(a, b),
      ),
    [data.records],
  );
  const rows = useMemo(() => all.filter((r) => matchRecord(r, filter)), [all, filter]);
  const active = all.find((r) => r.id === recordId);
  const selectedRecords = all.filter((r) => selected.has(r.id));

  return (
    <>
      <div className="shrink-0 border-b border-rule">
        <CalcTable
          label="Калькуляция"
          groups={[{ id: 'one', rows: [{ ...data.teacher, ...data.calculations }] }]}
          tolerance={tolerance}
          renderName={(r) => r.user.name}
        />
      </div>
      {/* поиск и быстрые выборы уезжают в шапку экрана: так при открытой панели видно 10 строк */}
      {toolbarSlot &&
        createPortal(
          <>
            <SearchInput className="w-56" label="Фильтр записей" placeholder="Дисциплина, группа" value={filter} onChange={onFilterChange} />
            <span className="flex items-center" role="group" aria-label="Быстрый выбор">
              {quickSelects.map((s) => (
                <Button
                  key={s.id}
                  compact
                  variant="quiet"
                  aria-label={'title' in s ? `Выбрать: ${s.title}` : `Выбрать: ${s.label}`}
                  onPress={() => setSelected(new Set(rows.filter(s.test).map((r) => r.id)))}
                >
                  {s.label}
                </Button>
              ))}
            </span>
          </>,
          toolbarSlot,
        )}
      {selectedRecords.length > 0 && (
        <div className="flex shrink-0 px-3 py-1">
          <BatchActions yearId={yearId} records={selectedRecords} onClear={() => setSelected(new Set())} />
        </div>
      )}
      <div ref={tableWrap} className="min-h-0 flex-1">
        <RecordsTable
          showDiscipline
          records={rows}
          activeId={recordId ?? null}
          onActiveChange={onRecordChange}
          onOpen={() => panelRef.current?.focus()}
          onEscape={() => (active ? onRecordChange(undefined) : onLeave())}
          selected={selected}
          onSelectedChange={setSelected}
          empty={all.length ? 'Нет записей по фильтру' : 'У преподавателя нет часов в этом году'}
        />
      </div>
      {active && (
        <RecordPanel
          key={active.id}
          ref={panelRef}
          yearId={yearId}
          record={active}
          collapsed={panelCollapsed}
          onToggleCollapsed={() => setPanelCollapsed((x) => !x)}
          onClose={focusTable}
          onAssigned={focusTable}
          onEditPlan={() => setPlanForm({ mode: 'edit', record: active })}
        />
      )}
      <RecordPlanForm yearId={yearId} state={planForm} onClose={() => setPlanForm(null)} onCreated={(r) => onRecordChange(r.id)} />
    </>
  );
}
