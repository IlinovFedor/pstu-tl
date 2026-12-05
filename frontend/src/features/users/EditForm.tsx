// Карточка пользователя: каждое поле сохраняется само. Пока новой роли не хватает кафедры или ставки,
// изменения копятся и уходят одним запросом.
import { useState } from 'react';
import { describeError, isApiError } from '@/api/errors';
import { useUpdateUser } from '@/api/queries/users';
import type { UserResponse } from '@/api/types';
import { Details } from '@/ui/DataState';
import { AutoTextField, Field } from '@/ui/fields';
import { draftErrors, draftOf, toRequest, type Draft, type DraftKey } from './form';
import { RoleFields } from './UserFields';

const labels: Record<DraftKey, string> = { name: 'ФИО', login: 'Логин', role: 'Роль', departmentId: 'Кафедра', wage: 'Ставка' };

export function EditForm({ user, track }: { user: UserResponse; track: <T>(fn: () => Promise<T>) => Promise<T> }) {
  const update = useUpdateUser(user.id);
  /** Изменения, которых ещё нет на сервере */
  const [pending, setPending] = useState<Partial<Draft>>({});
  /** Отказ сервера, который показывается у поля */
  const [rejected, setRejected] = useState<{ field: DraftKey; error: unknown } | null>(null);

  const values: Draft = { ...draftOf(user), ...pending };
  const errors = draftErrors(values, true);
  const missing = (Object.keys(errors) as DraftKey[]).map((k) => labels[k]);

  const commit = (patch: Partial<Draft>): Promise<unknown> => {
    const all = { ...pending, ...patch };
    const body = toRequest({ ...draftOf(user), ...all });
    setRejected(null);
    setPending(all);
    if (!body) return Promise.resolve();
    // вернули всё как было — отправлять нечего
    if (JSON.stringify(body) === JSON.stringify(toRequest(draftOf(user)))) {
      setPending({});
      return Promise.resolve();
    }
    return track(async () => {
      setRejected(null); // и при «Повторить»
      try {
        await update.mutateAsync((current) => {
          const next = toRequest({ ...draftOf(current), ...all });
          if (!next) throw new Error('заполнены не все поля');
          return next;
        });
      } catch (error) {
        if (isApiError(error, 'codeDuplicateLogin')) setRejected({ field: 'login', error });
        if (isApiError(error, 'codeTeacherHasHours')) {
          setRejected({ field: 'role', error });
          // роль не принята: возвращаем серверные роль, кафедру и ставку, иначе они уедут со следующей правкой
          setPending({});
        }
        throw error;
      }
      setPending((p) => Object.fromEntries(Object.entries(p).filter(([k, v]) => all[k as DraftKey] !== v)));
    });
  };

  const serverError = (field: DraftKey) => {
    if (rejected?.field !== field) return undefined;
    const { text, detail } = describeError(rejected.error);
    return (
      <>
        {text}
        {field === 'role' && ' Сначала снимите назначения.'}
        {detail && <Details text={detail} />}
      </>
    );
  };

  return (
    <div className="flex flex-col gap-3">
      {user.deletedAt && <div className="text-muted">Пользователь удалён и не может войти. Правка его не восстанавливает.</div>}
      {Object.keys(pending).length > 0 && missing.length > 0 && (
        <div role="status" className="border-l-3 border-warn pl-2">
          Пока не сохранено. Заполните: {missing.join(', ')}.
        </div>
      )}
      <Field label="ФИО" error={errors.name}>
        <AutoTextField label="ФИО" value={values.name} onCommit={(name) => commit({ name })} />
      </Field>
      <Field label="Логин" error={serverError('login') ?? errors.login}>
        <AutoTextField label="Логин" autoComplete="off" value={values.login} onCommit={(login) => commit({ login })} />
      </Field>
      <RoleFields
        values={values}
        errors={{ ...errors, role: serverError('role') }}
        currentRole={user.role}
        // отклонённое сохранение уже показано индикатором и у поля
        onChange={(p) => void commit(p).catch(() => {})}
      />
    </div>
  );
}
