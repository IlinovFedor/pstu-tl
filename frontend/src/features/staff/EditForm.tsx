// Карточка строки состава: должность и ставка сохраняются сами. Ставка есть только у преподавателей.
import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { describeError, isApiError } from '@/api/errors';
import { useUpdateYearTeacher, type YearTeacherRequest } from '@/api/queries/staff';
import type { Job, YearTeacher } from '@/api/types';
import { isTeacherJob, recordIssueShort } from '@/lib/labels';
import { Details } from '@/ui/DataState';
import { AutoNumberField, Field, Select } from '@/ui/fields';
import { jobOptions } from './view';

export function EditForm({
  yearId,
  row,
  track,
}: {
  yearId: string;
  row: YearTeacher;
  track: <T>(fn: () => Promise<T>) => Promise<T>;
}) {
  const update = useUpdateYearTeacher(yearId, row.userId);
  /** Выбранная должность, пока сервер её не принял */
  const [pendingJob, setPendingJob] = useState<Job | null>(null);
  /** Отказ 409 teacherHasHours: показывается у поля должности */
  const [rejected, setRejected] = useState<unknown>(null);
  const job = pendingJob ?? row.job;

  const commit = (patch: Partial<YearTeacherRequest>) =>
    track(async () => {
      setRejected(null);
      try {
        return await update.mutateAsync(patch);
      } catch (e) {
        if (isApiError(e, 'teacherHasHours')) setRejected(e);
        throw e;
      }
    });

  const changeJob = (next: Job) => {
    if (next === row.job) return;
    setPendingJob(next);
    void commit({ job: next })
      .catch(() => {})
      .finally(() => setPendingJob(null));
  };

  const hoursError = rejected ? describeError(rejected) : null;

  return (
    <div className="flex flex-col gap-3">
      {row.user.deletedAt && (
        <div className="text-muted">
          Пользователь удалён: войти не может, его часы в записях остаются (ошибка «{recordIssueShort.deletedTeacher}»).
        </div>
      )}
      {row.deletedAt && (
        <div className="border-l-3 border-warn pl-2">
          Удалён из состава года. Его назначения остались в записях и считаются в нагрузке (ошибка «
          {recordIssueShort.deletedYearTeacher}»). Правка не восстанавливает его в составе.
        </div>
      )}
      <Field
        label="Должность"
        error={
          hoursError && (
            <>
              {hoursError.text}{' '}
              <Link
                to="/years/$yearId/teachers/$teacherId"
                params={{ yearId, teacherId: row.userId }}
                className="text-accent hover:text-hover"
              >
                Записи преподавателя
              </Link>
              {hoursError.detail && <Details text={hoursError.detail} />}
            </>
          )
        }
      >
        <Select label="Должность" value={job} options={jobOptions} onChange={changeJob} />
      </Field>
      {isTeacherJob(job) ? (
        <Field label="Ставка" hint="Доля ставки в этом году: 1 — полная, например 0,5 или 0,75. От неё зависит норма часов.">
          <AutoNumberField
            label="Ставка"
            className="w-24"
            value={row.wage}
            min={0}
            onCommit={(wage) => commit({ wage: wage ?? 0 })}
          />
        </Field>
      ) : (
        <Field label="Ставка">
          <span className="text-muted">У диспетчера ставки нет, часы ему не назначаются.</span>
        </Field>
      )}
      <Field label="Учётка">
        <Link to="/users" search={{ id: row.userId }} className="text-accent hover:text-hover">
          {row.user.name}
        </Link>
      </Field>
    </div>
  );
}
