import { useState, type FormEvent } from 'react';
import { useCreateUser } from '@/api/queries/users';
import { isApiError } from '@/api/errors';
import { Button } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { Field, TextInput } from '@/ui/fields';
import { draftErrors, normalizeLogin, normalizeName, type Draft } from './form';

export function CreateForm({ onCancel, onCreated }: { onCancel: () => void; onCreated: (id: string) => void }) {
  const create = useCreateUser();
  const [draft, setDraft] = useState<Draft>({ name: '', login: '' });
  const [password, setPassword] = useState('');
  const [touched, setTouched] = useState(false);
  const errors = touched ? draftErrors(draft, false) : {};
  const duplicateLogin = isApiError(create.error, 'duplicateLogin');
  const duplicateName = isApiError(create.error, 'duplicateName');

  const patch = (p: Partial<Draft>) => {
    create.reset();
    setDraft((d) => ({ ...d, ...p }));
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (Object.keys(draftErrors(draft, false)).length || create.isPending) return;
    // пустой логин подставляет сервер
    const login = normalizeLogin(draft.login);
    create.mutate(
      { name: normalizeName(draft.name), login: login || undefined, password: password || undefined },
      { onSuccess: (u) => onCreated(u.id) },
    );
  };

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => e.key === 'Escape' && !e.defaultPrevented && onCancel()}
      className="flex flex-col gap-3"
    >
      {!duplicateLogin && !duplicateName && <FormError error={create.error} />}
      <Field label="ФИО" error={duplicateName ? <FormError error={create.error} /> : errors.name}>
        <TextInput
          autoFocus
          aria-label="ФИО"
          value={draft.name}
          invalid={duplicateName || !!errors.name}
          onChange={(name) => patch({ name })}
        />
      </Field>
      <Field
        label="Логин"
        hint="Если оставить пустым, сервер составит из ФИО."
        error={duplicateLogin ? <FormError error={create.error} /> : errors.login}
      >
        <TextInput
          aria-label="Логин"
          autoComplete="off"
          value={draft.login}
          invalid={duplicateLogin || !!errors.login}
          onChange={(login) => patch({ login })}
        />
      </Field>
      <Field label="Начальный пароль" hint="Необязательно. Без пароля пользователь не сможет войти.">
        <TextInput
          type="password"
          aria-label="Начальный пароль"
          autoComplete="new-password"
          value={password}
          onChange={setPassword}
        />
      </Field>
      <p className="text-sm text-muted">Должность и ставку задают в составе каждого учебного года.</p>
      <div className="flex gap-2">
        <Button type="submit" variant="primary" isDisabled={create.isPending}>
          Создать
        </Button>
        <Button onPress={onCancel}>Отмена</Button>
      </div>
    </form>
  );
}
