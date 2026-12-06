// Карточка пользователя: ФИО и логин сохраняются сами, каждое поле отдельным запросом.
import { useState } from 'react';
import { describeError, isApiError } from '@/api/errors';
import { useUpdateUser } from '@/api/queries/users';
import type { UserResponse } from '@/api/types';
import { Details } from '@/ui/DataState';
import { AutoTextField, Field } from '@/ui/fields';
import { draftErrors, draftOf, toRequest, type Draft, type DraftKey } from './form';

export function EditForm({ user, track }: { user: UserResponse; track: <T>(fn: () => Promise<T>) => Promise<T> }) {
  const update = useUpdateUser(user.id);
  /** Отказ сервера, который показывается у поля */
  const [rejected, setRejected] = useState<{ field: DraftKey; error: unknown } | null>(null);
  const [invalid, setInvalid] = useState<Partial<Record<DraftKey, string>>>({});

  const commit = (patch: Partial<Draft>): Promise<unknown> => {
    const field = Object.keys(patch)[0] as DraftKey;
    const errors = draftErrors({ ...draftOf(user), ...patch }, true);
    setRejected(null);
    setInvalid(errors);
    if (errors[field]) return Promise.reject(new Error(errors[field]));
    return track(async () => {
      setRejected(null); // и при «Повторить»
      try {
        await update.mutateAsync((current) => {
          const body = toRequest({ ...draftOf(current), ...patch });
          if (!body) throw new Error('заполнены не все поля');
          return body;
        });
      } catch (error) {
        if (isApiError(error, 'duplicateLogin')) setRejected({ field: 'login', error });
        if (isApiError(error, 'duplicateName')) setRejected({ field: 'name', error });
        throw error;
      }
    });
  };

  const serverError = (field: DraftKey) => {
    if (rejected?.field !== field) return undefined;
    const { text, detail } = describeError(rejected.error);
    return (
      <>
        {text}
        {detail && <Details text={detail} />}
      </>
    );
  };

  return (
    <div className="flex flex-col gap-3">
      {user.deletedAt && <div className="text-muted">Пользователь удалён и не может войти. Правка его не восстанавливает.</div>}
      <Field label="ФИО" error={serverError('name') ?? invalid.name}>
        <AutoTextField label="ФИО" value={user.name} onCommit={(name) => commit({ name })} />
      </Field>
      <Field label="Логин" error={serverError('login') ?? invalid.login}>
        <AutoTextField label="Логин" autoComplete="off" value={user.login} onCommit={(login) => commit({ login })} />
      </Field>
      <p className="text-sm text-muted">Должность и ставка задаются в составе каждого учебного года («Состав» в разделах года).</p>
    </div>
  );
}
