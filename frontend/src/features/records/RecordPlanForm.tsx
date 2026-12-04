// «Править план» и «+ Запись»: диалог с полями плана записи — дисциплина, группы с подгруппами, семестр, вид,
// часы, студенты. Правка сохраняется кнопкой «Сохранить», создание — «Создать».
import { useState, type FormEvent } from 'react';
import { X } from 'lucide-react';
import { useCatalog } from '@/api/queries/common';
import { emptyRecordRequest, toRecordRequest, useCreateRecord, useReplaceRecord } from '@/api/queries/records';
import type { RecordRequest, RecordResponse, RecordType } from '@/api/types';
import { recordTypeLabel, recordTypes, recordTypeShort, subgroupLabel } from '@/lib/labels';
import { Button, IconButton } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { DialogBody, DialogFooter, ModalDialog } from '@/ui/Dialog';
import { EntityCombo } from '@/ui/EntityCombo';
import { Field, NumberInput, Select } from '@/ui/fields';
import { Icon } from '@/ui/Icon';

export type PlanFormState = { mode: 'edit'; record: RecordResponse } | { mode: 'create'; disciplineId: string } | null;

export function RecordPlanForm({
  yearId,
  state,
  onClose,
  onCreated,
}: {
  yearId: string;
  state: PlanFormState;
  onClose: () => void;
  onCreated?: (r: RecordResponse) => void;
}) {
  return (
    <ModalDialog
      isOpen={!!state}
      onOpenChange={(o) => !o && onClose()}
      title={state?.mode === 'edit' ? 'План записи' : 'Новая запись'}
      width={560}
    >
      {state && <PlanForm key={state.mode === 'edit' ? state.record.id : 'new'} yearId={yearId} state={state} onClose={onClose} onCreated={onCreated} />}
    </ModalDialog>
  );
}

function PlanForm({
  yearId,
  state,
  onClose,
  onCreated,
}: {
  yearId: string;
  state: NonNullable<PlanFormState>;
  onClose: () => void;
  onCreated?: (r: RecordResponse) => void;
}) {
  const disciplines = useCatalog('disciplines', true);
  const groups = useCatalog('groups', true);
  const create = useCreateRecord(yearId);
  const replace = useReplaceRecord(yearId);
  const [form, setForm] = useState<RecordRequest>(() =>
    state.mode === 'edit' ? toRecordRequest(state.record) : emptyRecordRequest(state.disciplineId),
  );
  const [hours, setHours] = useState<number | null>(form.hours);
  const [students, setStudents] = useState<number | null>(form.students);
  const [touched, setTouched] = useState(false);
  const mutation = state.mode === 'edit' ? replace : create;

  const set = (p: Partial<RecordRequest>) => setForm((f) => ({ ...f, ...p }));
  const groupItems = (groups.data ?? []).map((g) => ({ id: g.id, name: g.displayName, deleted: !!g.deletedAt }));
  const invalid = { hours: hours === null, students: students === null, discipline: !form.disciplineId };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (invalid.hours || invalid.students || invalid.discipline) return;
    const body: RecordRequest = { ...form, hours: hours!, students: students! };
    if (state.mode === 'edit') {
      replace.mutate({ recordId: state.record.id, body }, { onSuccess: onClose });
    } else {
      create.mutate(body, {
        onSuccess: (r) => {
          onCreated?.(r);
          onClose();
        },
      });
    }
  };

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-col">
      <DialogBody className="flex flex-col gap-3">
        {state.mode === 'edit' && (
          <div role="note" className="flex items-center gap-2 border-l-3 border-warn pl-2">
            Данные разойдутся с файлом УМУ
          </div>
        )}
        <FormError error={mutation.error} />
        <Field label="Дисциплина" error={touched && invalid.discipline ? 'Выберите дисциплину' : undefined}>
          <EntityCombo
            label="Дисциплина"
            items={(disciplines.data ?? []).map((d) => ({ id: d.id, name: d.name, deleted: !!d.deletedAt }))}
            value={form.disciplineId || null}
            onChange={(id) => set({ disciplineId: id ?? '' })}
          />
        </Field>
        <div className="flex flex-col gap-1">
          <span className="text-sm font-medium text-muted">Группы</span>
          {form.groups.map((g, i) => (
            <div key={i} className="flex items-center gap-2">
              <EntityCombo
                label={`Группа ${i + 1}`}
                className="flex-1"
                items={groupItems}
                exclude={form.groups.map((x) => x.groupId)}
                value={g.groupId || null}
                onChange={(id) => id && set({ groups: form.groups.map((x, j) => (j === i ? { ...x, groupId: id } : x)) })}
              />
              <Select
                label="Подгруппа"
                className="w-40"
                value={g.subgroup}
                onChange={(v) => set({ groups: form.groups.map((x, j) => (j === i ? { ...x, subgroup: v } : x)) })}
                options={([0, 1, 2] as const).map((s) => ({ id: s, label: subgroupLabel[s] }))}
              />
              <IconButton label="Убрать группу" onPress={() => set({ groups: form.groups.filter((_, j) => j !== i) })}>
                <Icon as={X} />
              </IconButton>
            </div>
          ))}
          <AddGroup
            items={groupItems}
            exclude={form.groups.map((x) => x.groupId)}
            onAdd={(id) => set({ groups: [...form.groups, { groupId: id, subgroup: 0 }] })}
          />
        </div>
        <div className="grid grid-cols-4 gap-3">
          <Field label="Семестр">
            <Select
              label="Семестр"
              value={form.term}
              onChange={(v) => set({ term: v })}
              options={[
                { id: 1 as const, label: '1' },
                { id: 2 as const, label: '2' },
              ]}
            />
          </Field>
          <Field label="Вид">
            <Select<RecordType>
              label="Вид занятий"
              value={form.recordType}
              onChange={(v) => set({ recordType: v })}
              options={recordTypes.map((t) => ({ id: t, label: recordTypeShort[t], description: recordTypeLabel[t] }))}
            />
          </Field>
          <Field label="Часы" error={touched && invalid.hours ? 'Число ≥ 0' : undefined}>
            <NumberInput aria-label="Часы" value={hours} onChange={setHours} invalid={touched && invalid.hours} />
          </Field>
          <Field label="Студентов" error={touched && invalid.students ? 'Число ≥ 0' : undefined}>
            <NumberInput aria-label="Студентов" value={students} onChange={setStudents} invalid={touched && invalid.students} />
          </Field>
        </div>
      </DialogBody>
      <DialogFooter>
        <Button onPress={onClose}>Отмена</Button>
        <Button type="submit" variant="primary" isDisabled={mutation.isPending}>
          {state.mode === 'edit' ? 'Сохранить' : 'Создать'}
        </Button>
      </DialogFooter>
    </form>
  );
}

/** Строка добавления группы: выбор в комбобоксе сразу добавляет группу */
function AddGroup({ items, exclude, onAdd }: { items: { id: string; name: string; deleted?: boolean }[]; exclude: string[]; onAdd: (id: string) => void }) {
  const [n, setN] = useState(0);
  return (
    <EntityCombo
      key={n}
      label="Добавить группу"
      placeholder="+ группа…"
      items={items}
      exclude={exclude}
      value={null}
      onChange={(id) => {
        if (!id) return;
        onAdd(id);
        setN((x) => x + 1);
      }}
    />
  );
}
