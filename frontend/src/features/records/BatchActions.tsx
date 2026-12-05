// Массовые действия над выбранными записями (BatchRecordsEdit): назначить, снять назначения, пометить.
// Каждое действие — через ConfirmDialog с объёмом; `logSet: null` в ответе — «Без изменений».
import { useState } from 'react';
import { Dialog, DialogTrigger, Popover } from 'react-aria-components';
import { useTeachers } from '@/api/queries/common';
import { useBatchRecords, type BatchEdit } from '@/api/queries/records';
import type { RecordResponse } from '@/api/types';
import { formatHours, formatNumber, plural } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { EntityCombo } from '@/ui/EntityCombo';
import { Checkbox } from '@/ui/fields';
import { MenuButton } from '@/ui/Menu';
import { useToast } from '@/ui/Toast';

const nRecords = (n: number) => `${n} ${plural(n, 'запись', 'записи', 'записей')}`;

export function BatchActions({
  yearId,
  records,
  onClear,
}: {
  yearId: string;
  /** Выбранные записи */
  records: RecordResponse[];
  onClear: () => void;
}) {
  const batch = useBatchRecords(yearId);
  const confirm = useConfirm();
  const toast = useToast();
  const n = records.length;
  const ids = records.map((r) => r.id);
  const plan = records.reduce((s, r) => s + r.hours, 0);
  const distributed = records.reduce((s, r) => s + r.distributedHours, 0);
  const flaggedCount = records.filter((r) => r.flagged).length;

  const run = async (body: Omit<BatchEdit, 'recordIds'>) => {
    try {
      const res = await batch.mutateAsync({ recordIds: ids, ...body });
      if (!res.logSet) toast.info('Без изменений');
    } catch (e) {
      toast.error(e, 'Массовая правка не выполнена');
    }
  };

  const assign = async (teacher: { id: string; name: string }, isExtra: boolean) => {
    const ok = await confirm({
      title: 'Назначить преподавателя',
      text: (
        <>
          Назначить {teacher.name} на {nRecords(n)} ({formatHours(plan)}){isExtra ? ' как доп. нагрузку' : ''}. Текущие
          назначения этих записей будут заменены.
        </>
      ),
      action: 'Назначить',
    });
    if (ok) await run({ assignTeacherId: teacher.id, assignIsExtra: isExtra });
  };

  const clear = async () => {
    const ok = await confirm({
      title: 'Снять назначения',
      text: `Снять все назначения у ${nRecords(n)}: освободится ${formatHours(distributed)}.`,
      action: 'Снять назначения',
    });
    if (ok) await run({ clearTeachers: true });
  };

  const flag = async (setFlagged: boolean) => {
    const ok = await confirm({
      title: setFlagged ? 'Пометить записи' : 'Снять пометку',
      text: setFlagged ? `Пометить ${nRecords(n)} как требующие внимания.` : `Снять пометку у ${nRecords(n)}.`,
      action: setFlagged ? 'Пометить' : 'Снять пометку',
    });
    if (ok) await run({ setFlagged });
  };

  return (
    <div className="flex items-center gap-2">
      <span className="text-muted">
        Выбрано {formatNumber(n)} · {formatHours(plan)}
      </span>
      <AssignPopover onAssign={assign} isDisabled={batch.isPending} />
      <Button compact onPress={clear} isDisabled={batch.isPending || distributed === 0}>
        Снять назначения
      </Button>
      <MenuButton
        compact
        label="Пометить ▾"
        isDisabled={batch.isPending}
        items={[
          { id: 'flag', label: 'Пометить', onAction: () => void flag(true), isDisabled: flaggedCount === n },
          { id: 'unflag', label: 'Снять пометку', onAction: () => void flag(false), isDisabled: flaggedCount === 0 },
        ]}
      />
      <Button compact variant="quiet" onPress={onClear}>
        Снять выбор
      </Button>
    </div>
  );
}

/** «Назначить…»: поповер с комбобоксом преподавателя и галкой «доп. нагрузка», затем подтверждение */
function AssignPopover({
  onAssign,
  isDisabled,
}: {
  onAssign: (t: { id: string; name: string }, isExtra: boolean) => void;
  isDisabled?: boolean;
}) {
  const teachers = useTeachers();
  const [open, setOpen] = useState(false);
  const [teacherId, setTeacherId] = useState<string | null>(null);
  const [isExtra, setIsExtra] = useState(false);
  const items = (teachers.data ?? []).map((t) => ({ id: t.id, name: t.name, deleted: !!t.deletedAt }));
  const chosen = items.find((t) => t.id === teacherId);

  const submit = () => {
    if (!chosen) return;
    setOpen(false);
    onAssign(chosen, isExtra);
  };

  return (
    <DialogTrigger isOpen={open} onOpenChange={setOpen}>
      <Button compact variant="primary" isDisabled={isDisabled}>
        Назначить…
      </Button>
      <Popover placement="bottom start" className="w-80 rounded-sm border border-border bg-bg">
        <Dialog aria-label="Назначить преподавателя" className="flex flex-col gap-2 border-t-2 border-accent p-3 outline-none">
          <EntityCombo
            label="Преподаватель"
            placeholder="Преподаватель…"
            autoFocus
            items={items}
            value={teacherId}
            onChange={setTeacherId}
          />
          <Checkbox isSelected={isExtra} onChange={setIsExtra}>
            Доп. нагрузка
          </Checkbox>
          <div className="flex justify-end gap-2">
            <Button compact onPress={() => setOpen(false)}>
              Отмена
            </Button>
            <Button compact variant="primary" isDisabled={!chosen} onPress={submit}>
              Назначить
            </Button>
          </div>
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}
