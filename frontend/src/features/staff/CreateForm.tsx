// Добавление человека в состав года. Не заданные должность и ставка сервер берёт из последней строки человека
// в других годах; строк нет — должность обязательна, ставка 1. Удалённого из состава не добавляют, а восстанавливают.
import { useMemo, useState, type FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { describeError, isApiError } from '@/api/errors';
import { usersQuery } from '@/api/queries/common';
import { useCreateYearTeacher } from '@/api/queries/staff';
import type { Job, YearTeacher } from '@/api/types';
import { isTeacherJob } from '@/lib/labels';
import { Button } from '@/ui/Button';
import { Details, FormError } from '@/ui/DataState';
import { EntityCombo, type ComboItem } from '@/ui/EntityCombo';
import { Field, NumberInput, Select } from '@/ui/fields';
import { jobOptions } from './view';

/** Должность из последней строки человека в других годах */
const LATEST = 'latest';

export function CreateForm({
  yearId,
  staff,
  onCancel,
  onCreated,
  onRestore,
}: {
  yearId: string;
  /** Весь состав года, включая удалённых */
  staff: YearTeacher[];
  onCancel: () => void;
  /** Открыть строку человека (id пользователя) */
  onCreated: (userId: string) => void;
  /** Восстановить удалённого из состава */
  onRestore: (row: YearTeacher) => void;
}) {
  const users = useQuery(usersQuery({ showDeleted: true }));
  const create = useCreateYearTeacher(yearId);
  const [userId, setUserId] = useState<string | null>(null);
  const [job, setJob] = useState<Job | typeof LATEST>(LATEST);
  const [wage, setWage] = useState<number | null>(null);
  const [touched, setTouched] = useState(false);

  const rows = useMemo(() => new Map(staff.map((t) => [t.userId, t])), [staff]);
  // живые строки уже в составе; удалённые пользователи в работу не берутся
  const items = useMemo<ComboItem[]>(
    () =>
      (users.data ?? [])
        .filter((u) => !u.deletedAt && !(rows.has(u.id) && !rows.get(u.id)!.deletedAt))
        .sort((a, b) => a.name.localeCompare(b.name, 'ru'))
        .map((u) => ({ id: u.id, name: u.name, description: rows.has(u.id) ? 'удалён из состава' : undefined })),
    [users.data, rows],
  );

  const row = userId ? rows.get(userId) : undefined;
  const deletedRow = row?.deletedAt ? row : undefined;
  const existing = row && !row.deletedAt ? row : undefined;
  const dispatcher = job !== LATEST && !isTeacherJob(job);
  const conflict = isApiError(create.error, 'alreadyInYear');
  // 400 без должности: строк человека в других годах нет, взять её неоткуда
  const needsJob = isApiError(create.error, 'jobRequired');

  const reset = () => create.reset();

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (!userId || row || create.isPending) return;
    create.mutate(
      {
        userId,
        job: job === LATEST ? undefined : job,
        wage: dispatcher || wage === null ? undefined : wage,
      },
      { onSuccess: (row) => onCreated(row.userId) },
    );
  };

  return (
    <form
      onSubmit={submit}
      // Esc в открытом списке закрывает список, а не форму
      onKeyDown={(e) => e.key === 'Escape' && !e.defaultPrevented && (e.target as HTMLElement).ariaExpanded !== 'true' && onCancel()}
      className="flex flex-col gap-3"
    >
      {!conflict && !needsJob && <FormError error={create.error} />}
      <Field
        label="Человек"
        hint="Учётки заводятся в «Пользователях». Импорт шахматки добавляет преподавателей сам."
        error={touched && !userId ? 'Выберите человека' : undefined}
      >
        {/* комбобокс берёт список один раз, поэтому монтируется заново, когда пользователи загрузились */}
        <EntityCombo
          key={users.data ? 'ready' : 'loading'}
          autoFocus
          label="Человек"
          placeholder="ФИО…"
          items={items}
          value={userId}
          isInvalid={touched && !userId}
          onChange={(id) => {
            reset();
            setUserId(id);
          }}
        />
      </Field>
      {users.error != null && <FormError error={users.error} />}

      {row || conflict ? (
        <div role="status" className="flex flex-col items-start gap-2 border-l-3 border-warn pl-2">
          <span>
            {deletedRow
              ? 'Человек удалён из состава этого года. Его можно восстановить с прежними должностью и ставкой.'
              : existing
                ? 'Человек уже в составе этого года.'
                : describeError(create.error).text}
          </span>
          {deletedRow ? (
            <Button variant="primary" onPress={() => onRestore(deletedRow)}>
              Восстановить в составе
            </Button>
          ) : (
            existing && (
              <Button onPress={() => onCreated(existing.userId)}>Открыть строку</Button>
            )
          )}
        </div>
      ) : (
        <>
          <Field
            label="Должность"
            hint={job === LATEST ? 'Как в последнем году, где человек был в составе.' : undefined}
            error={
              needsJob && (
                <>
                  Человека нет в составах других лет, взять должность неоткуда. Выберите её.
                  {describeError(create.error).detail && <Details text={describeError(create.error).detail!} />}
                </>
              )
            }
          >
            <Select
              label="Должность"
              value={job}
              options={[{ id: LATEST, label: 'Из прошлых лет' }, ...jobOptions]}
              onChange={(v) => {
                reset();
                setJob(v);
              }}
            />
          </Field>
          {!dispatcher && (
            <Field
              label="Ставка"
              hint="Пусто — как в последнем году, где человек был в составе, иначе 1. Например 0,5 или 0,75."
            >
              <NumberInput
                aria-label="Ставка"
                className="w-24"
                placeholder="авто"
                value={wage}
                min={0}
                onChange={(v) => {
                  reset();
                  setWage(v);
                }}
              />
            </Field>
          )}
        </>
      )}

      <div className="flex gap-2">
        {!row && (
          <Button type="submit" variant="primary" isDisabled={create.isPending}>
            Добавить
          </Button>
        )}
        <Button onPress={onCancel}>Отмена</Button>
      </div>
    </form>
  );
}
