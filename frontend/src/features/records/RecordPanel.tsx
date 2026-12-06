// Панель активной записи (снизу, сворачивается). Высота по содержимому — от 216px до половины экрана, так что
// назначения видны целиком; за верхний край высоту можно задать мышью, двойной клик возвращает «по содержимому».
// Всё сохраняется автоматически: каждое изменение — отдельный PUT /records/{id} с записью целиком и отдельная
// операция в журнале.
import { forwardRef, useImperativeHandle, useRef, useState } from 'react';
import { ChevronDown, ChevronUp, Flag, History, Pencil, RotateCcw, Trash2, X } from 'lucide-react';
import { useCatalog } from '@/api/queries/common';
import { useDeleteRecord, useRecordHistory, useRestoreRecord, useUpdateRecord, type RecordPatch } from '@/api/queries/records';
import { useYearTeacherItems } from '@/api/queries/staff';
import type { RecordRequest, RecordResponse } from '@/api/types';
import { formatHours } from '@/lib/format';
import { recordIssueShort, recordIssueText, requirementLabel, requirements, requirementShort } from '@/lib/labels';
import { Button, IconButton } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { EntityCombo } from '@/ui/EntityCombo';
import { AutoNumberField, AutoTextField, Checkbox } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { MenuButton } from '@/ui/Menu';
import { ResizeHandle, useStoredSize } from '@/ui/resize';
import { SaveIndicator, useSaveStatus } from '@/ui/save';
import { CompleteMark, RefName, RemainTag, Tag, WarnTag } from '@/ui/StatusBadge';
import { useToast } from '@/ui/Toast';
import { remainder, recordTitle } from './view';

export type RecordPanelHandle = { focus: () => void };

const sum = (ts: RecordRequest['teachers']) => ts.reduce((s, t) => s + t.hours, 0);

export const RecordPanel = forwardRef<
  RecordPanelHandle,
  {
    yearId: string;
    record: RecordResponse;
    collapsed: boolean;
    onToggleCollapsed: () => void;
    /** Esc внутри панели: закрыть и вернуть фокус в таблицу */
    onClose: () => void;
    /** «Править план» */
    onEditPlan: () => void;
    /** Выбран преподаватель (новый или вместо прежнего): фокус уходит в таблицу, чтобы с клавиатуры перейти к следующей записи */
    onAssigned?: () => void;
  }
>(function RecordPanel({ yearId, record: r, collapsed, onToggleCollapsed, onClose, onEditPlan, onAssigned }, ref) {
  const update = useUpdateRecord(yearId);
  const del = useDeleteRecord(yearId);
  const restore = useRestoreRecord(yearId);
  const save = useSaveStatus();
  const confirm = useConfirm();
  const toast = useToast();
  const teachers = useYearTeacherItems(yearId);
  const classrooms = useCatalog('classrooms', true);
  const [adding, setAdding] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const history = useRecordHistory(yearId, historyOpen ? r.id : null);
  const [height, setHeight] = useStoredSize('record-panel');
  const sectionRef = useRef<HTMLElement>(null);
  const firstRef = useRef<HTMLInputElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);

  useImperativeHandle(ref, () => ({
    focus: () => {
      if (collapsed) onToggleCollapsed();
      requestAnimationFrame(() => (firstRef.current ?? addRef.current)?.focus());
    },
  }));

  const commit = (patch: RecordPatch['patch']) => save.track(() => update.mutateAsync({ recordId: r.id, patch }));
  const setTeacher = (i: number, p: Partial<RecordRequest['teachers'][number]>) =>
    commit((x) => ({ ...x, teachers: x.teachers.map((t, j) => (j === i ? { ...t, ...p } : t)) }));

  const teacherItems = teachers.items;
  // комбобокс берёт список один раз, поэтому монтируется заново, когда состав года загрузился
  const ready = teachers.isLoading ? 'loading' : 'ready';
  const classroomItems = (classrooms.data ?? []).map((c) => ({ id: c.id, name: c.name, description: c.building.name, deleted: !!c.deletedAt }));
  const rest = remainder(r);
  const assigned = r.teachers.map((t) => t.teacherId);

  const addTeacher = (id: string | null) => {
    if (!id) return;
    setAdding(false);
    // новый преподаватель сразу получает остаток часов записи
    // фокус в таблицу сразу, не дожидаясь сервера: комбобокс исчезнет, а следующая ↓ не должна пропасть.
    // Ошибку сохранения покажет индикатор панели
    onAssigned?.();
    commit((x) => ({ ...x, teachers: [...x.teachers, { teacherId: id, hours: Math.max(0, x.hours - sum(x.teachers)), isExtra: false }] })).catch(
      () => {},
    );
  };

  // строка назначения пересоздаётся с новым преподавателем, поэтому фокус сразу уходит в таблицу
  const replaceTeacher = (i: number, id: string) => {
    onAssigned?.();
    setTeacher(i, { teacherId: id }).catch(() => {});
  };

  const remove = async () => {
    const ok = await confirm({
      title: 'Удалить запись',
      text: (
        <>
          Удалить запись «{recordTitle(r)}»?
          {r.teachers.length > 0 && ' Назначения останутся, но не будут считаться в нагрузке, пока запись удалена.'}
        </>
      ),
      action: 'Удалить',
    });
    if (ok) save.track(() => del.mutateAsync(r.id)).catch((e) => toast.error(e, 'Запись не удалена'));
  };

  return (
    <section
      ref={sectionRef}
      aria-label="Запись"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.defaultPrevented) {
          e.stopPropagation();
          onClose();
        }
      }}
      className={collapsed ? 'shrink-0 border-t border-rule' : 'relative flex shrink-0 flex-col border-t border-rule'}
      style={collapsed ? undefined : height ? { height } : { minHeight: 216, maxHeight: '50dvh' }}
    >
      {!collapsed && (
        <ResizeHandle
          axis="y"
          invert
          className="-top-1"
          min={120}
          max={window.innerHeight - 160}
          label="Высота панели записи"
          start={() => sectionRef.current?.offsetHeight ?? 216}
          onResize={setHeight}
          onReset={() => setHeight(undefined)}
        />
      )}
      <header className="flex h-9 shrink-0 items-center gap-3 px-3">
        <h2 className="text-md font-bold">Запись</h2>
        <span className="min-w-0 truncate text-muted" title={recordTitle(r)}>
          <RefName r={r.discipline} /> · {recordTitle(r)}
        </span>
        {r.deletedAt && <Tag tone="muted">удалена</Tag>}
        <div className="ml-auto flex shrink-0 items-center gap-2">
          <SaveIndicator state={save.state} />
          <IconButton compact label={collapsed ? 'Развернуть панель' : 'Свернуть панель'} onPress={onToggleCollapsed}>
            <Icon as={collapsed ? ChevronUp : ChevronDown} />
          </IconButton>
        </div>
      </header>

      {!collapsed && (
        <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-x-6 px-3 pb-2">
          {/* Назначения */}
          <div className="scroll-y flex min-h-0 flex-col gap-1">
            <div className="text-sm font-medium text-muted">Назначения</div>
            {r.teachers.map((t, i) => (
              <div key={`${t.teacherId}-${i}-${ready}`} className="flex items-center gap-2">
                <EntityCombo
                  ref={i === 0 ? firstRef : undefined}
                  label="Преподаватель"
                  className="w-56"
                  items={teacherItems}
                  exclude={assigned}
                  value={t.teacherId}
                  onChange={(id) => id && id !== t.teacherId && replaceTeacher(i, id)}
                />
                <AutoNumberField label="Часы" className="w-16" value={t.hours} onCommit={(v) => setTeacher(i, { hours: v ?? 0 })} />
                <span className="text-sm text-muted">ч</span>
                <Checkbox isSelected={t.isExtra} onChange={(v) => void setTeacher(i, { isExtra: v }).catch(() => {})}>
                  <span title="Доп. нагрузка">доп</span>
                </Checkbox>
                <IconButton
                  compact
                  label="Снять назначение"
                  onPress={() => void commit((x) => ({ ...x, teachers: x.teachers.filter((_, j) => j !== i) })).catch(() => {})}
                >
                  <Icon as={X} />
                </IconButton>
              </div>
            ))}
            {adding || r.teachers.length === 0 ? (
              <div className="flex items-center gap-2">
                <EntityCombo
                  key={ready}
                  ref={r.teachers.length === 0 ? firstRef : undefined}
                  autoFocus={adding}
                  label="Новый преподаватель"
                  placeholder="Преподаватель…"
                  className="w-56"
                  items={teacherItems}
                  exclude={assigned}
                  value={null}
                  onChange={addTeacher}
                />
                <span className="text-sm text-muted">получит остаток {formatHours(Math.max(0, rest))}</span>
              </div>
            ) : (
              <div>
                <Button ref={addRef} compact variant="quiet" onPress={() => setAdding(true)}>
                  + преподаватель
                </Button>
              </div>
            )}
            <div className="flex items-center gap-2">
              {rest > 0 && <RemainTag>Осталось {formatHours(rest)}</RemainTag>}
              {rest === 0 && !r.deletedAt && (
                <span className="flex items-center gap-1 text-muted">
                  <CompleteMark /> Распределено полностью
                </span>
              )}
              {rest < 0 && !r.issues.includes('overDistributed') && <WarnTag>Перераспределено на {formatHours(-rest)}</WarnTag>}
              {rest > 0 && r.teachers.length > 0 && (
                <MenuButton
                  compact
                  variant="quiet"
                  label="Отдать остаток ▾"
                  items={r.teachers.map((t, i) => ({
                    id: String(i),
                    label: `${t.teacher?.name ?? '?'} +${formatHours(rest)}`,
                    onAction: () => void setTeacher(i, { hours: t.hours + rest }).catch(() => {}),
                  }))}
                />
              )}
            </div>
            {r.issues.length > 0 && (
              <ul className="flex flex-col gap-1">
                {r.issues.map((i) => (
                  <li key={i} className="flex items-start gap-2">
                    <WarnTag>{i === 'overDistributed' ? `${recordIssueShort[i]} на ${formatHours(-rest)}` : recordIssueShort[i]}</WarnTag>
                    <span>{recordIssueText[i]}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Поля расписания и действия */}
          <div className="flex min-h-0 flex-col gap-2">
            <div className="flex items-center gap-3">
              <label className="flex items-center gap-2">
                <span className="text-sm font-medium text-muted">Поток</span>
                <AutoNumberField label="№ потока" nullable className="w-14" value={r.stream} onCommit={(v) => commit((x) => ({ ...x, stream: v }))} />
              </label>
              <div className="flex min-w-0 flex-1 items-center gap-2">
                <span className="text-sm font-medium text-muted">Ауд.</span>
                <EntityCombo
                  label="Аудитория"
                  placeholder="не задана"
                  className="min-w-0 flex-1"
                  items={classroomItems}
                  value={r.classroom?.id ?? null}
                  onChange={(id) => id !== (r.classroom?.id ?? null) && id && void commit((x) => ({ ...x, classroomId: id })).catch(() => {})}
                />
                {r.classroom && (
                  <IconButton compact label="Убрать аудиторию" onPress={() => void commit((x) => ({ ...x, classroomId: null })).catch(() => {})}>
                    <Icon as={X} />
                  </IconButton>
                )}
              </div>
            </div>
            <div className="flex items-center gap-3">
              <span className="text-sm font-medium text-muted">Треб.</span>
              {requirements.map((q) => (
                <Checkbox
                  key={q}
                  isSelected={r.requirements.includes(q)}
                  onChange={(v) =>
                    void commit((x) => ({
                      ...x,
                      requirements: v ? requirements.filter((k) => k === q || x.requirements.includes(k)) : x.requirements.filter((k) => k !== q),
                    })).catch(() => {})
                  }
                >
                  <span title={requirementLabel[q]}>{requirementShort[q]}</span>
                </Checkbox>
              ))}
              <span className="ml-2 text-sm font-medium text-muted" title="Часов в неделю: 1-я и 2-я неделя до смены расписания, 1-я и 2-я после">
                Недели
              </span>
              {(['beforeWeek1', 'beforeWeek2', 'afterWeek1', 'afterWeek2'] as const).map((k, i) => (
                <AutoNumberField
                  key={k}
                  label={['Нед. 1 до смены', 'Нед. 2 до смены', 'Нед. 1 после смены', 'Нед. 2 после смены'][i]}
                  title={['Нед. 1 до смены', 'Нед. 2 до смены', 'Нед. 1 после смены', 'Нед. 2 после смены'][i]}
                  className="w-11"
                  value={r[k]}
                  onCommit={(v) => commit((x) => ({ ...x, [k]: v ?? 0 }))}
                />
              ))}
            </div>
            <label className="flex items-center gap-2">
              <span className="text-sm font-medium text-muted">Комм.</span>
              <AutoTextField label="Комментарий" className="flex-1" value={r.comment} onCommit={(v) => commit((x) => ({ ...x, comment: v }))} />
            </label>
            <div className="mt-auto flex flex-wrap items-center gap-1">
              <Button
                compact
                variant={r.flagged ? 'secondary' : 'quiet'}
                icon={<Icon as={Flag} />}
                aria-pressed={r.flagged}
                onPress={() => void commit((x) => ({ ...x, flagged: !x.flagged })).catch(() => {})}
              >
                {r.flagged ? 'Снять пометку' : 'Пометка'}
              </Button>
              <Button compact variant="quiet" icon={<Icon as={History} />} onPress={() => setHistoryOpen(true)}>
                История
              </Button>
              <Button compact variant="quiet" icon={<Icon as={Pencil} />} onPress={onEditPlan}>
                Править план
              </Button>
              {r.deletedAt ? (
                <Button
                  compact
                  variant="quiet"
                  icon={<Icon as={RotateCcw} />}
                  onPress={() => void save.track(() => restore.mutateAsync(r.id)).catch((e) => toast.error(e, 'Запись не восстановлена'))}
                >
                  Восстановить
                </Button>
              ) : (
                <Button compact variant="quiet" icon={<Icon as={Trash2} />} onPress={() => void remove()}>
                  Удалить
                </Button>
              )}
            </div>
          </div>
        </div>
      )}
      <HistoryDrawer
        isOpen={historyOpen}
        onClose={() => setHistoryOpen(false)}
        title={`История · ${r.discipline.name} · ${recordTitle(r)}`}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </section>
  );
});
